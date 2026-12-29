package roles

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
)

// Roles with a scope (docs/konzept-vereinsstruktur.md, part 4-i;
// docs/rollen.md, "Rollen mit Geltungsbereich"): a role assigned to an
// account for one department and all its sub-departments (table
// scoped_role_assignments, migration 0046). This file is the only reader
// and writer of that table; a test fails if another file names it. Every
// other check of rights (HasRight, the escalation rules, effective_admins,
// HoldersOfAny, the rights at sign-in, roledir) sees club-wide roles only,
// so a reader that does not know scopes fails closed. Only Scope turns an
// assignment with a scope into a right, and only for the members of its
// departments.

// Audit actions of assignments with a scope; the target is the account,
// details "role" and "department" (ids only).
const (
	ActionScopeAssign   = "role.scope_assign"
	ActionScopeUnassign = "role.scope_unassign"
)

// CodeNotScopable is the field code of a right change that would give a
// role assigned with a scope a right that acts club-wide only.
const CodeNotScopable = "not_scopable"

// ErrNotScopable means the role has a right, or a prerequisite of one,
// that acts club-wide only (access.Scopable), so it cannot be assigned
// with a scope (HTTP 400 not_scopable).
var ErrNotScopable = errors.New("roles: the role has a right that acts club-wide only")

// NotScopableError is ErrNotScopable for one role, so the answer can name
// it (errors.Is(err, ErrNotScopable) holds).
type NotScopableError struct {
	RoleID, RoleName string
}

func (e *NotScopableError) Error() string {
	return fmt.Sprintf("roles: the role %q has a right that acts club-wide only", e.RoleID)
}

func (e *NotScopableError) Is(target error) bool { return target == ErrNotScopable }

// Message explains the refusal to people, naming the role.
func (e *NotScopableError) Message() string {
	return fmt.Sprintf("The role %q cannot be given for one department only: it contains rights that always apply to the whole club. "+
		"For one department, a role may hold nothing but reading and editing members (core.members.read, core.members.write).", e.RoleName)
}

// ScopedAssignment is a role assigned to an account for a department and
// its sub-departments.
type ScopedAssignment struct {
	Principal    string
	RoleID       string
	RoleName     string
	DepartmentID string
	CreatedAt    time.Time
}

// eligibleScoped is the condition "the assignment s counts today ?": the
// account a is a regular, unlocked account whose member m exists, is not
// erased and has not left, as for roles through groups (eligibleMember).
const eligibleScoped = `JOIN accounts a ON a.id = s.principal_id
	JOIN members m ON m.id = a.member_id
	WHERE ` + eligibleMember

// Scope tells where principalID holds right today: club-wide (All, the
// rule of HasRight) or for the departments of its assignments with a scope
// whose role lists right, each with all its sub-departments as the tree is
// today. Assignments count only for an eligible account (eligibleScoped),
// never for a guest, a locked account or one whose member has left, and
// never for a right that is not scopable or explicit (access.Explicit).
// Any error gives an empty scope.
func (s *Service) Scope(ctx context.Context, principalID string, right access.Right) (access.Scope, error) {
	return s.scope(ctx, s.st.DB(), principalID, right)
}

// ScopeTx is Scope in tx, for a decision that must hold with the rest of
// the transaction (package clubimport).
func (s *Service) ScopeTx(ctx context.Context, tx *sql.Tx, principalID string, right access.Right) (access.Scope, error) {
	return s.scope(ctx, tx, principalID, right)
}

func (s *Service) scope(ctx context.Context, q Querier, principalID string, right access.Right) (access.Scope, error) {
	all, err := s.hasRight(ctx, q, principalID, right)
	if err != nil {
		return access.Scope{}, err
	}
	if all {
		return access.Scope{All: true}, nil
	}
	if !s.Catalog().Has(right) || !validPrincipal(principalID) || !access.Scopable(right) || access.Explicit(right) {
		return access.Scope{}, nil
	}
	rows, err := q.QueryContext(ctx, `WITH RECURSIVE sub(id) AS (
			SELECT s.department_id FROM scoped_role_assignments s `+eligibleScoped+`
				AND s.principal_id = ?
				AND EXISTS (SELECT 1 FROM role_rights r WHERE r.role_id = s.role_id AND r."right" = ?)
			UNION SELECT d.id FROM departments d JOIN sub ON d.parent_id = sub.id)
		SELECT id FROM sub ORDER BY id`, s.today(), principalID, string(right))
	if err != nil {
		return access.Scope{}, fmt.Errorf("roles: scope: %w", err)
	}
	depts, err := scanStrings(rows)
	if err != nil {
		return access.Scope{}, fmt.Errorf("roles: scope: %w", err)
	}
	if len(depts) == 0 {
		return access.Scope{}, nil
	}
	return access.Scope{Departments: depts}, nil
}

// AuthorizeScope identifies the principal of r and asks Scope. Without the
// right anywhere it returns access.Forbidden(right); a failed check
// returns a wrapped error and an empty scope.
func (a *authorizer) AuthorizeScope(r *http.Request, right access.Right) (access.Principal, access.Scope, error) {
	p, err := a.id.Identify(r)
	if err != nil {
		return access.Principal{}, access.Scope{}, err
	}
	sc, err := a.svc.Scope(r.Context(), p.ID, right)
	if err != nil {
		return access.Principal{}, access.Scope{}, fmt.Errorf("roles: authorize scope: %w", err)
	}
	if sc.Empty() {
		return access.Principal{}, access.Scope{}, access.Forbidden(right)
	}
	return p, sc, nil
}

var _ access.ScopeAuthorizer = (*authorizer)(nil)

// AssignScoped gives principalID the role roleID for the department
// departmentID and its sub-departments, on behalf of by, under the rules of
// AssignAs: by must be allowed to assign the role, which needs every right
// of it club-wide; the account must exist, be no guest, not be locked and
// its member must have no leaving date (field codes of AssignAs). "admin"
// is never assigned with a scope (ErrAdminNotAllowed), nor a role with a
// right or prerequisite that is not scopable (ErrNotScopable). An unknown
// department is a ValidationError department=unknown, checked after the
// rights of by. Assigning again changes nothing. Records role.scope_assign.
func (s *Service) AssignScoped(ctx context.Context, by audit.Actor, principalID, roleID, departmentID string) error {
	if err := checkActor(by); err != nil {
		return err
	}
	if !validPrincipal(principalID) {
		return invalidPrincipal()
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		role, err := getRole(ctx, tx, roleID)
		if err != nil {
			return err
		}
		if role.ID == AdminRole || role.Builtin {
			return ErrAdminNotAllowed
		}
		if err := s.mayManage(ctx, tx, by, role); err != nil {
			return err
		}
		if !s.scopable(role) {
			return &NotScopableError{RoleID: role.ID, RoleName: role.Name}
		}
		if err := departmentExists(ctx, tx, departmentID); err != nil {
			return err
		}
		st, err := accountState(ctx, tx, principalID)
		if err != nil {
			return err
		}
		switch {
		case !st.exists:
			return &ValidationError{Fields: map[string]string{"principal": CodeUnknownAccount}}
		case st.guest:
			return &ValidationError{Fields: map[string]string{"principal": CodeGuest}}
		case st.disabled:
			return &ValidationError{Fields: map[string]string{"principal": CodeAccountDisabled}}
		case st.leaving:
			return &ValidationError{Fields: map[string]string{"principal": CodeMemberLeaving}}
		}
		return s.insertScoped(ctx, tx, by, principalID, roleID, departmentID, nil)
	})
	if err != nil {
		return fmt.Errorf("roles: assign with scope: %w", err)
	}
	return nil
}

// insertScoped stores the assignment after the checks of AssignScoped and
// records role.scope_assign with the details role, department and extra.
// An existing assignment changes nothing.
func (s *Service) insertScoped(ctx context.Context, tx *sql.Tx, by audit.Actor, principalID, roleID, departmentID string, extra map[string]string) error {
	res, err := tx.ExecContext(ctx,
		`INSERT INTO scoped_role_assignments (principal_id, role_id, department_id, created_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT (principal_id, role_id, department_id) DO NOTHING`,
		principalID, roleID, departmentID, s.timestamp())
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	details := map[string]string{"role": roleID, "department": departmentID}
	maps.Copy(details, extra)
	return s.record(ctx, tx, by, ActionScopeAssign, principalTarget(principalID), details)
}

// scopable reports whether every right of role and every prerequisite of
// them is scopable. A stored right outside the catalog (a removed module)
// is not.
func (s *Service) scopable(role Role) bool {
	for _, r := range s.Catalog().WithRequirements(role.Rights) {
		if !access.Scopable(r) {
			return false
		}
	}
	return true
}

// departmentExists returns a ValidationError department=unknown unless
// the department id exists. It reads only the id of departments.
func departmentExists(ctx context.Context, q Querier, id string) error {
	var ok bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM departments WHERE id = ?)`, id).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return &ValidationError{Fields: map[string]string{"department": "unknown"}}
	}
	return nil
}

// UnassignScoped withdraws the role roleID for the department departmentID
// from principalID on behalf of by, under the rules of UnassignAs.
// Withdrawing an assignment that does not exist changes nothing. Records
// role.scope_unassign.
func (s *Service) UnassignScoped(ctx context.Context, by audit.Actor, principalID, roleID, departmentID string) error {
	if err := checkActor(by); err != nil {
		return err
	}
	if !validPrincipal(principalID) {
		return invalidPrincipal()
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		role, err := getRole(ctx, tx, roleID)
		if err != nil {
			return err
		}
		if err := s.mayManage(ctx, tx, by, role); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM scoped_role_assignments WHERE principal_id = ? AND role_id = ? AND department_id = ?`,
			principalID, roleID, departmentID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		if err := s.record(ctx, tx, by, ActionScopeUnassign, principalTarget(principalID),
			map[string]string{"role": roleID, "department": departmentID}); err != nil {
			return err
		}
		return s.changed(ctx, tx, by)
	})
	if err != nil {
		return fmt.Errorf("roles: unassign with scope: %w", err)
	}
	return nil
}

// ScopedOf returns the assignments with a scope of the role roleID,
// sorted by principal and department; ErrNotFound for an unknown role.
func (s *Service) ScopedOf(ctx context.Context, roleID string) ([]ScopedAssignment, error) {
	db := s.st.DB()
	if _, err := getRole(ctx, db, roleID); err != nil {
		return nil, fmt.Errorf("roles: scoped of role: %w", err)
	}
	out, err := scopedWhere(ctx, db, `s.role_id = ?`, roleID)
	if err != nil {
		return nil, fmt.Errorf("roles: scoped of role: %w", err)
	}
	return out, nil
}

// ScopedOfPrincipal returns the assignments with a scope of principalID,
// sorted by role and department, for the access report (GDPR Art. 15).
func (s *Service) ScopedOfPrincipal(ctx context.Context, principalID string) ([]ScopedAssignment, error) {
	if !validPrincipal(principalID) {
		return nil, invalidPrincipal()
	}
	out, err := scopedWhere(ctx, s.st.DB(), `s.principal_id = ?`, principalID)
	if err != nil {
		return nil, fmt.Errorf("roles: scoped of principal: %w", err)
	}
	return out, nil
}

func scopedWhere(ctx context.Context, q Querier, where string, args ...any) ([]ScopedAssignment, error) {
	rows, err := q.QueryContext(ctx, `SELECT s.principal_id, s.role_id, r.name, s.department_id, s.created_at
		FROM scoped_role_assignments s JOIN roles r ON r.id = s.role_id
		WHERE `+where+` ORDER BY s.principal_id, s.role_id, s.department_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ScopedAssignment{}
	for rows.Next() {
		var a ScopedAssignment
		var created string
		if err := rows.Scan(&a.Principal, &a.RoleID, &a.RoleName, &a.DepartmentID, &created); err != nil {
			return nil, err
		}
		if a.CreatedAt, err = time.Parse(time.RFC3339, created); err != nil {
			return nil, fmt.Errorf("scoped assignment: created_at: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// scopedRolesOf returns the roles principal holds with a scope, sorted by
// id, for the escalation rules of RemovePrincipal.
func scopedRolesOf(ctx context.Context, q Querier, principal string) ([]Role, error) {
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT role_id FROM scoped_role_assignments WHERE principal_id = ?`, principal)
	if err != nil {
		return nil, err
	}
	ids, err := scanStrings(rows)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	return rolesByID(ctx, q, ids)
}

// removeScoped withdraws every assignment with a scope of principal in tx
// and records role.scope_unassign for each; it returns how many there
// were. The caller has checked the rules (mayRemove).
func (s *Service) removeScoped(ctx context.Context, tx *sql.Tx, by audit.Actor, principal string) (int, error) {
	held, err := scopedWhere(ctx, tx, `s.principal_id = ?`, principal)
	if err != nil || len(held) == 0 {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM scoped_role_assignments WHERE principal_id = ?`, principal); err != nil {
		return 0, err
	}
	for _, a := range held {
		if err := s.record(ctx, tx, by, ActionScopeUnassign, principalTarget(principal),
			map[string]string{"role": a.RoleID, "department": a.DepartmentID}); err != nil {
			return 0, err
		}
	}
	return len(held), nil
}

// recordRoleDeleted records role.scope_unassign with reason
// ReasonRoleDeleted for each assignment with a scope of the role id, which
// the deletion of the role takes along (ON DELETE CASCADE).
func (s *Service) recordRoleDeleted(ctx context.Context, tx *sql.Tx, by audit.Actor, id string) error {
	held, err := scopedWhere(ctx, tx, `s.role_id = ?`, id)
	if err != nil {
		return err
	}
	for _, a := range held {
		if err := s.record(ctx, tx, by, ActionScopeUnassign, principalTarget(a.Principal),
			map[string]string{"role": id, "department": a.DepartmentID, "reason": ReasonRoleDeleted}); err != nil {
			return err
		}
	}
	return nil
}

// checkScopedRights returns a ValidationError rights=CodeNotScopable if
// the role id is assigned with a scope and next adds a right that is not
// scopable, before the trigger of migration 0046 would refuse it.
func checkScopedRights(ctx context.Context, tx *sql.Tx, id string, next, old []access.Right) error {
	added := slices.ContainsFunc(next, func(r access.Right) bool { return !slices.Contains(old, r) && !access.Scopable(r) })
	if !added {
		return nil
	}
	var scoped bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM scoped_role_assignments WHERE role_id = ?)`, id).Scan(&scoped); err != nil {
		return err
	}
	if scoped {
		return &ValidationError{Fields: map[string]string{"rights": CodeNotScopable}}
	}
	return nil
}

// DepartmentHasScopedRoles reports whether a role is assigned with a scope
// for the department id itself, in q: such a department is not deleted
// (departments.Service.SetInUseCheck, HTTP 409 in_use).
func (s *Service) DepartmentHasScopedRoles(ctx context.Context, q Querier, id string) (bool, error) {
	var used bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM scoped_role_assignments WHERE department_id = ?)`, id).Scan(&used); err != nil {
		return false, fmt.Errorf("roles: department has scoped roles: %w", err)
	}
	return used, nil
}

// ScopedRolesOn returns, sorted, the roles assigned with a scope for one
// of the departments deptIDs, read in q: moving a department below them
// widens their scope (package rolereach).
func (s *Service) ScopedRolesOn(ctx context.Context, q Querier, deptIDs []string) ([]string, error) {
	if len(deptIDs) == 0 {
		return []string{}, nil
	}
	list, err := json.Marshal(deptIDs)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT role_id FROM scoped_role_assignments
		WHERE department_id IN (SELECT value FROM json_each(?)) ORDER BY role_id`, string(list))
	if err != nil {
		return nil, fmt.Errorf("roles: scoped roles on departments: %w", err)
	}
	ids, err := scanStrings(rows)
	if err != nil {
		return nil, fmt.Errorf("roles: scoped roles on departments: %w", err)
	}
	return ids, nil
}
