// Package roles holds the core's roles and rights: a role bundles rights
// from the catalog (core rights plus rights from module manifests), and
// principals get roles. NewAuthorizer checks every API call against them.
//
// Everything is forbidden unless a role allows it. The role "admin" is
// built in and holds every right of the catalog implicitly, including
// rights added later, except the explicit ones (access.Explicit): those
// only a role that lists them gives, also to an admin.
//
// Escalation rules (after Kubernetes RBAC) apply in the service, not only
// in the HTTP handler: an actor who is not admin needs core.roles.write,
// may only create, rename, change, delete, assign or withdraw roles whose
// rights they all hold themselves, may only grant or revoke rights they
// hold, and can neither assign nor withdraw "admin". Only users hold
// roles; module and system actors pass these checks only where a method
// says so (Assign, RemovePrincipal). The last account holding "admin"
// cannot lose it, nor can the last effective administrator (view
// effective_admins, migration 0036), whoever acts.
//
// An account also holds the roles bound to the groups its member is in
// today (groups.go, BindGroup); every reader of the roles of an account
// goes through effectiveRoles, and the escalation rules count those roles
// of the actor as well. "admin" is never bound to a group.
//
// Principals are account IDs, and roles are only assigned to existing,
// active accounts whose member has no leaving date. The check reads the
// accounts table and left_on of members in the assigning transaction,
// without importing package auth or members; triggers from migrations
// 0007, 0009 and 0026 back it. Assignments from older databases whose principal
// has no account grant nothing, never count as an administrator and can
// still be withdrawn.
//
// Every change is written to the audit log in the same transaction.
// Principal IDs are pseudonymous; they never appear in logs.
package roles

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store"
)

// AdminRole is the built-in role that holds every right of the catalog
// except the explicit ones.
const AdminRole = "admin"

const maxNameLen = 64

// Field error codes, returned per field in a ValidationError.
const (
	CodeRequired     = "required"
	CodeTooLong      = "too_long"
	CodeInvalid      = "invalid"
	CodeInvalidChars = "invalid_chars"
	CodeReserved     = "reserved"
	CodeUnknownRight = "unknown_right"
	// CodeMissingRequirement means a right of the role lacks one of its
	// prerequisites (Catalog.Requires) that the stored role did not lack
	// already.
	CodeMissingRequirement = "missing_requirement"
	// CodeUnknownAccount means there is no account for the principal.
	CodeUnknownAccount = "unknown_account"
	// CodeAccountDisabled means the account is locked and gets no role.
	CodeAccountDisabled = "account_disabled"
	// CodeMemberLeaving means the account's member has a leaving date and
	// the account gets no new role: on that day its roles end without a
	// further check (auth.LockLeftMembers).
	CodeMemberLeaving = "member_leaving"
	// CodeGuest means the account is a guest, which never gets a role.
	CodeGuest = "guest"
)

// Audit actions.
const (
	ActionCreate      = "role.create"
	ActionRename      = "role.rename"
	ActionDelete      = "role.delete"
	ActionRightGrant  = "role.right_grant"
	ActionRightRevoke = "role.right_revoke"
	ActionAssign      = "role.assign"
	ActionUnassign    = "role.unassign"
)

// ReasonRoleDeleted is the detail "reason" of the role.unassign entries
// DeleteRole writes for each holder of the deleted role.
const ReasonRoleDeleted = "role_deleted"

var (
	// ErrNotFound means there is no role with the given id.
	ErrNotFound = errors.New("roles: not found")
	// ErrExists means a role with the given id exists already.
	ErrExists = errors.New("roles: role exists")
	// ErrBuiltin means the change would alter a built-in role.
	ErrBuiltin = errors.New("roles: built-in role cannot be changed")
	// ErrLastAdmin means the change would leave no account with AdminRole
	// or no effective administrator (view effective_admins).
	ErrLastAdmin = errors.New("roles: would remove the last administrator")
	// ErrChanged means a role is no longer as ApplyDefinitions expected it.
	ErrChanged = errors.New("roles: the role changed in the meantime")
)

// systemActor is recorded for Assign, which runs without rights check.
var systemActor = audit.Actor{Type: audit.ActorSystem, ID: "roles"}

var (
	roleIDPattern    = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)
	principalPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

// reservedID would collide with the API path /api/v1/roles/rights.
const reservedID = "rights"

// ValidationError lists the invalid fields with a code each. It never
// carries the rejected values.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("roles: invalid input in %d field(s)", len(e.Fields))
}

// Role is a stored role. Rights are the stored rights, sorted; AdminRole
// has none stored but holds the whole catalog. Stored rights that are no
// longer in the catalog (removed module) have no effect.
type Role struct {
	ID        string
	Name      string
	Builtin   bool
	Rights    []access.Right
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Service manages roles, rights and assignments in the core store.
type Service struct {
	st  *store.Store
	log *audit.Log
	// catalog is swapped as a whole when modules come or go (SetCatalog).
	catalog atomic.Pointer[Catalog]
	now     func() time.Time
	// afterChange runs in every transaction that may take a right away,
	// see SetAfterChange.
	afterChange func(ctx context.Context, tx *sql.Tx, by audit.Actor) error
	// groups backs roles through groups, see SetGroupRoles.
	groups GroupResolver
}

// SetAfterChange sets a hook that runs at the end of every transaction
// that may take a right away from an account (SetRights,
// ApplyDefinitions, DeleteRole, UnassignAs, RemovePrincipal), with the
// actor. vos-core revokes there the open guest links of members who lost
// core.guests.invite. An error aborts the change. Call it before the
// service is used.
func (s *Service) SetAfterChange(hook func(ctx context.Context, tx *sql.Tx, by audit.Actor) error) {
	s.afterChange = hook
}

// changed runs the hook of SetAfterChange in tx.
func (s *Service) changed(ctx context.Context, tx *sql.Tx, by audit.Actor) error {
	if s.afterChange == nil {
		return nil
	}
	return s.afterChange(ctx, tx, by)
}

// New returns a service on st that records changes in log and accepts the
// rights of cat.
func New(st *store.Store, log *audit.Log, cat Catalog) (*Service, error) {
	if st == nil {
		return nil, errors.New("roles: store is nil")
	}
	if log == nil {
		return nil, errors.New("roles: audit log is nil")
	}
	if cat.set == nil {
		return nil, errNoCatalog
	}
	s := &Service{st: st, log: log, now: time.Now}
	s.catalog.Store(&cat)
	return s, nil
}

// Catalog returns the rights roles may grant.
func (s *Service) Catalog() Catalog { return *s.catalog.Load() }

// SetCatalog replaces the rights roles may grant, for modules installed or
// removed while the core runs. Stored rights outside the new catalog stay
// stored but have no effect, as after a restart.
func (s *Service) SetCatalog(cat Catalog) error {
	if cat.set == nil {
		return errNoCatalog
	}
	s.catalog.Store(&cat)
	return nil
}

func (s *Service) timestamp() string { return s.now().UTC().Format(time.RFC3339) }

// ListRoles returns all roles sorted by id.
func (s *Service) ListRoles(ctx context.Context) ([]Role, error) {
	rs, err := listRoles(ctx, s.st.DB(), "")
	if err != nil {
		return nil, fmt.Errorf("roles: list: %w", err)
	}
	return rs, nil
}

// GetRole returns the role with id or ErrNotFound.
func (s *Service) GetRole(ctx context.Context, id string) (Role, error) {
	r, err := getRole(ctx, s.st.DB(), id)
	if err != nil {
		return Role{}, fmt.Errorf("roles: get: %w", err)
	}
	return r, nil
}

// RolesOf returns the roles principalID holds today, directly and
// through groups, sorted by id.
func (s *Service) RolesOf(ctx context.Context, principalID string) ([]Role, error) {
	held, err := s.RolesWithOrigins(ctx, principalID)
	if err != nil {
		return nil, err
	}
	out := make([]Role, 0, len(held))
	for _, h := range held {
		out = append(out, h.Role)
	}
	return out, nil
}

// DirectRolesOf returns the roles assigned to principalID itself, sorted
// by id, without those through groups: what a lock remembers and an
// unlock may restore (package auth). Roles through groups come back by
// themselves once the account is active again.
func (s *Service) DirectRolesOf(ctx context.Context, principalID string) ([]Role, error) {
	if !validPrincipal(principalID) {
		return nil, invalidPrincipal()
	}
	rs, err := listRoles(ctx, s.st.DB(), principalID)
	if err != nil {
		return nil, fmt.Errorf("roles: direct roles of principal: %w", err)
	}
	return rs, nil
}

// Principals returns the principals holding the role id, sorted.
func (s *Service) Principals(ctx context.Context, id string) ([]string, error) {
	db := s.st.DB()
	if _, err := getRole(ctx, db, id); err != nil {
		return nil, fmt.Errorf("roles: principals: %w", err)
	}
	out, err := principalsOf(ctx, db, id)
	if err != nil {
		return nil, fmt.Errorf("roles: principals: %w", err)
	}
	return out, nil
}

// principalsOf returns the principals holding the role id, sorted.
func principalsOf(ctx context.Context, q Querier, id string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT principal_id FROM role_assignments WHERE role_id = ? ORDER BY principal_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// HasRight reports whether principalID holds right through one of the
// roles it holds today, directly or through a group. A right outside the
// catalog is never held, not even by admin. An error grants nothing.
func (s *Service) HasRight(ctx context.Context, principalID string, right access.Right) (bool, error) {
	return s.hasRight(ctx, s.st.DB(), principalID, right)
}

// HasRightTx is HasRight in tx, for checks that must see the changes of
// the transaction (package guests).
func (s *Service) HasRightTx(ctx context.Context, tx *sql.Tx, principalID string, right access.Right) (bool, error) {
	return s.hasRight(ctx, tx, principalID, right)
}

func (s *Service) hasRight(ctx context.Context, q Querier, principalID string, right access.Right) (bool, error) {
	if !s.Catalog().Has(right) || !validPrincipal(principalID) {
		return false, nil
	}
	held, err := s.effectiveRoles(ctx, q, principalID)
	if err != nil {
		return false, fmt.Errorf("roles: has right: %w", err)
	}
	if len(held) == 0 {
		return false, nil
	}
	ids := make([]string, 0, len(held))
	for _, h := range held {
		// Admin holds every right except the explicit ones.
		if h.ID == AdminRole && !access.Explicit(right) {
			return true, nil
		}
		ids = append(ids, h.ID)
	}
	list, err := json.Marshal(ids)
	if err != nil {
		return false, fmt.Errorf("roles: has right: %w", err)
	}
	var ok bool
	if err := q.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM role_rights WHERE role_id IN (SELECT value FROM json_each(?)) AND "right" = ?)`,
		string(list), string(right)).Scan(&ok); err != nil {
		return false, fmt.Errorf("roles: has right: %w", err)
	}
	return ok, nil
}

// HoldersOfAny returns the principals that hold at least one of rights
// club-wide, by the rule of HasRight: only rights of the catalog count,
// admin holds every one of them except the explicit ones, and roles
// through groups count. It reads the assignments once, for a whole list
// instead of one principal at a time (package helperdir).
func (s *Service) HoldersOfAny(ctx context.Context, rights []access.Right) (map[string]bool, error) {
	cat := s.Catalog()
	var listed []any
	implied := ""
	for _, r := range rights {
		if !cat.Has(r) {
			continue
		}
		listed = append(listed, string(r))
		if !access.Explicit(r) {
			implied = AdminRole
		}
	}
	holders := map[string]bool{}
	if len(listed) == 0 {
		return holders, nil
	}
	// An empty role ID matches no assignment.
	rows, err := s.st.DB().QueryContext(ctx,
		`SELECT DISTINCT a.principal_id FROM role_assignments a
		WHERE a.role_id = ? OR EXISTS (
			SELECT 1 FROM role_rights r WHERE r.role_id = a.role_id AND r."right" IN (?`+strings.Repeat(", ?", len(listed)-1)+`))`,
		append([]any{implied}, listed...)...)
	if err != nil {
		return nil, fmt.Errorf("roles: holders: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("roles: holders: %w", err)
		}
		if validPrincipal(id) {
			holders[id] = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("roles: holders: %w", err)
	}
	rows, err = s.st.DB().QueryContext(ctx,
		`SELECT DISTINCT role_id FROM role_rights WHERE "right" IN (?`+strings.Repeat(", ?", len(listed)-1)+`)`, listed...)
	if err != nil {
		return nil, fmt.Errorf("roles: holders: %w", err)
	}
	roleIDs, err := scanStrings(rows)
	if err != nil {
		return nil, fmt.Errorf("roles: holders: %w", err)
	}
	if len(roleIDs) == 0 {
		return holders, nil
	}
	viaGroups, err := s.groupHolders(ctx, s.st.DB(), roleIDs)
	if err != nil {
		return nil, fmt.Errorf("roles: holders: %w", err)
	}
	for _, accounts := range viaGroups {
		for id := range accounts {
			holders[id] = true
		}
	}
	return holders, nil
}

// Guest reports whether accountID is a guest account
// (access.ModuleViewer); false for an unknown account. It reads only id
// and kind of accounts.
func (s *Service) Guest(ctx context.Context, accountID string) (bool, error) {
	var guest bool
	err := s.st.DB().QueryRowContext(ctx, `SELECT kind = 'guest' FROM accounts WHERE id = ?`, accountID).Scan(&guest)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("roles: guest: %w", err)
	}
	return guest, nil
}

// HasMember reports whether the account is bound to a member
// (access.SelfServiceViewer); false for an unknown account.
func (s *Service) HasMember(ctx context.Context, accountID string) (bool, error) {
	var member bool
	err := s.st.DB().QueryRowContext(ctx, `SELECT member_id IS NOT NULL FROM accounts WHERE id = ?`, accountID).Scan(&member)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("roles: has member: %w", err)
	}
	return member, nil
}

// GuestHosts returns the account IDs of the active hosts of guestID
// (access.ModuleViewer), sorted: the regular, unlocked accounts of the
// members whose "My helpers" list it, while guestID is an unlocked guest.
// It is the rule of the helper directory (package helperdir); a member as
// helper has no hosts here.
func (s *Service) GuestHosts(ctx context.Context, guestID string) ([]string, error) {
	rows, err := s.st.DB().QueryContext(ctx, `SELECT DISTINCT ha.id
		FROM helper_relations r
		JOIN accounts g ON g.id = r.helper_account_id AND g.kind = 'guest' AND g.disabled_at IS NULL
		JOIN accounts ha ON ha.member_id = r.host_member_id AND ha.kind = 'regular' AND ha.disabled_at IS NULL
		WHERE r.helper_account_id = ?
		ORDER BY ha.id`, guestID)
	if err != nil {
		return nil, fmt.Errorf("roles: guest hosts: %w", err)
	}
	defer rows.Close()
	hosts := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("roles: guest hosts: %w", err)
		}
		hosts = append(hosts, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("roles: guest hosts: %w", err)
	}
	return hosts, nil
}

var (
	_ access.ModuleViewer      = (*Service)(nil)
	_ access.SelfServiceViewer = (*Service)(nil)
)

var _ access.Scoper = (*Service)(nil)

// CreateRole stores a new role. Every right must be in the catalog and,
// unless by is admin, held by by. The rights check comes before the check
// for an existing id, so an actor who may not create the role does not
// learn whether the id is taken (403 before 409).
func (s *Service) CreateRole(ctx context.Context, by audit.Actor, id, name string, rights []access.Right) (Role, error) {
	if err := checkActor(by); err != nil {
		return Role{}, err
	}
	fields := map[string]string{}
	checkRoleID(fields, id)
	name = checkName(fields, name)
	rights = normRights(rights)
	cat := s.Catalog()
	checkRights(fields, cat, rights, nil)
	if len(fields) > 0 {
		return Role{}, &ValidationError{Fields: fields}
	}
	ts := s.timestamp()
	role := Role{ID: id, Name: name, Rights: rights}
	role.CreatedAt, _ = time.Parse(time.RFC3339, ts)
	role.UpdatedAt = role.CreatedAt
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		g, err := s.grantsOf(ctx, tx, by)
		if err != nil {
			return err
		}
		if !g.mayManage(role) {
			return access.ErrForbidden
		}
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM roles WHERE id = ?)`, id).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrExists
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES (?, ?, 0, ?, ?)`,
			id, name, ts, ts); err != nil {
			return err
		}
		if err := s.record(ctx, tx, by, ActionCreate, roleTarget(id), nil); err != nil {
			return err
		}
		return s.changeRights(ctx, tx, by, id, rights, nil)
	})
	if err != nil {
		return Role{}, fmt.Errorf("roles: create %s: %w", id, err)
	}
	return role, nil
}

// RenameRole changes the display name of a role.
func (s *Service) RenameRole(ctx context.Context, by audit.Actor, id, name string) (Role, error) {
	if err := checkActor(by); err != nil {
		return Role{}, err
	}
	fields := map[string]string{}
	name = checkName(fields, name)
	if len(fields) > 0 {
		return Role{}, &ValidationError{Fields: fields}
	}
	var role Role
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		if role, err = s.loadForChange(ctx, tx, by, id); err != nil {
			return err
		}
		if role.Name == name {
			return nil
		}
		ts := s.timestamp()
		role.Name = name
		role.UpdatedAt, _ = time.Parse(time.RFC3339, ts)
		if _, err := tx.ExecContext(ctx, `UPDATE roles SET name = ?, updated_at = ? WHERE id = ?`, name, ts, id); err != nil {
			return err
		}
		return s.record(ctx, tx, by, ActionRename, roleTarget(id), nil)
	})
	if err != nil {
		return Role{}, fmt.Errorf("roles: rename: %w", err)
	}
	return role, nil
}

// SetRights replaces the rights of a role. New rights must be in the
// catalog; stored rights outside the catalog may be kept. Unless by is
// admin, by must hold every right of the role before and after. A new
// sensitive right (Sensitive) on a role bound to a rule group needs a
// confirmation: SetRights fails with a ConfirmationError there, see
// SetRightsConfirmed.
func (s *Service) SetRights(ctx context.Context, by audit.Actor, id string, rights []access.Right) (Role, error) {
	return s.SetRightsConfirmed(ctx, by, id, rights, nil)
}

// SetRightsConfirmed is SetRights with the confirmation for a new
// sensitive right on a role bound to a rule group: confirmReach must equal
// the number of eligible accounts the role reaches through all its groups
// (GroupsOfRole), else it fails with a ConfirmationError naming it.
func (s *Service) SetRightsConfirmed(ctx context.Context, by audit.Actor, id string, rights []access.Right, confirmReach *int) (Role, error) {
	if err := checkActor(by); err != nil {
		return Role{}, err
	}
	rights = normRights(rights)
	var role Role
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		// Validation needs the stored rights, so it runs after the lookup.
		if role, err = getRole(ctx, tx, id); err != nil {
			return err
		}
		if role.Builtin {
			return ErrBuiltin
		}
		fields := map[string]string{}
		checkRights(fields, s.Catalog(), rights, role.Rights)
		if len(fields) > 0 {
			return &ValidationError{Fields: fields}
		}
		g, err := s.grantsOf(ctx, tx, by)
		if err != nil {
			return err
		}
		if !g.mayManage(role) || !g.mayManage(Role{ID: id, Rights: rights}) {
			return access.ErrForbidden
		}
		if slices.Equal(role.Rights, rights) {
			return nil
		}
		if sensitive := addedSensitive(rights, role.Rights); len(sensitive) > 0 {
			ruleGroups, err := ruleGroupsOf(ctx, tx, id)
			if err != nil {
				return err
			}
			if len(ruleGroups) > 0 {
				all, err := groupsOf(ctx, tx, id)
				if err != nil {
					return err
				}
				if err := s.confirmReach(ctx, tx, all, sensitive, confirmReach); err != nil {
					return err
				}
			}
		}
		if err := s.changeRights(ctx, tx, by, id, rights, role.Rights); err != nil {
			return err
		}
		ts := s.timestamp()
		role.Rights = rights
		role.UpdatedAt, _ = time.Parse(time.RFC3339, ts)
		if _, err = tx.ExecContext(ctx, `UPDATE roles SET updated_at = ? WHERE id = ?`, ts, id); err != nil {
			return err
		}
		return s.changed(ctx, tx, by)
	})
	if err != nil {
		return Role{}, fmt.Errorf("roles: set rights: %w", err)
	}
	return role, nil
}

// Change is one role definition ApplyDefinitions brings about. Create
// adds the role ID with Name and Rights; otherwise the role ID must still
// be named FromName with the rights FromRights, and gets Name and Rights.
type Change struct {
	ID     string
	Create bool
	Name   string
	Rights []access.Right
	// FromName and FromRights are what the caller saw of an existing role.
	FromName   string
	FromRights []access.Right
	// ConfirmReach confirms a new sensitive right on a role bound to a
	// rule group, as in SetRightsConfirmed; nil cannot confirm it.
	ConfirmReach *int
}

// ApplyDefinitions applies all changes in one transaction, or none. Each
// passes the checks of CreateRole, RenameRole and SetRights: valid id and
// name, rights from the catalog (rights of an existing role outside the
// catalog may stay), and the escalation rules with by as actor. A new
// sensitive right on a role bound to a rule group needs Change.ConfirmReach
// (a ConfirmationError if it differs from the reach); without it a
// ValidationError with rights=CodeConfirmationRequired. A name
// must not have spaces around it, so the stored name is the given one.
// A role to create that exists already, a role to change that is gone,
// built in or not as expected fails with ErrChanged; built-in roles and
// assignments are never touched. The audit entries are those of the
// single methods.
func (s *Service) ApplyDefinitions(ctx context.Context, by audit.Actor, changes []Change) error {
	return s.ApplyDefinitionsFrom(ctx, by, Origin{}, changes)
}

// Origin names where the changes of ApplyDefinitionsFrom come from. A
// non-empty Source and Module are added as "source" and "module" to the
// details of every audit entry the changes write.
type Origin struct {
	Source string
	Module string
}

// SourceModuleHint is the Origin.Source of roles taken over from the
// suggested roles of a module manifest (provides.role_hints).
const SourceModuleHint = "module_hint"

// details returns d with the keys of o added, in a new map; nil when both
// are empty.
func (o Origin) details(d map[string]string) map[string]string {
	if o.Source == "" && o.Module == "" {
		return d
	}
	out := make(map[string]string, len(d)+2)
	for k, v := range d {
		out[k] = v
	}
	if o.Source != "" {
		out["source"] = o.Source
	}
	if o.Module != "" {
		out["module"] = o.Module
	}
	return out
}

// ApplyDefinitionsFrom is ApplyDefinitions whose audit entries name
// origin.
func (s *Service) ApplyDefinitionsFrom(ctx context.Context, by audit.Actor, origin Origin, changes []Change) error {
	next, err := s.checkChanges(by, changes)
	if err != nil {
		return err
	}
	err = s.st.Tx(ctx, func(tx *sql.Tx) error { return s.applyIn(ctx, tx, by, origin, next) })
	if err != nil {
		return fmt.Errorf("roles: apply definitions: %w", err)
	}
	return nil
}

// checkChanges validates changes without the database: the checks of
// ApplyDefinitions that need no transaction. It returns them with sorted
// rights.
func (s *Service) checkChanges(by audit.Actor, changes []Change) ([]Change, error) {
	if err := checkActor(by); err != nil {
		return nil, err
	}
	cat := s.Catalog()
	next := make([]Change, len(changes))
	for i, c := range changes {
		fields := map[string]string{}
		if c.Create {
			checkRoleID(fields, c.ID)
		}
		if name := checkName(fields, c.Name); name != c.Name && fields["name"] == "" {
			fields["name"] = CodeInvalidChars
		}
		c.Rights, c.FromRights = normRights(c.Rights), normRights(c.FromRights)
		old := c.FromRights
		if c.Create {
			old = nil
		}
		checkRights(fields, cat, c.Rights, old)
		if len(fields) > 0 {
			return nil, &ValidationError{Fields: fields}
		}
		next[i] = c
	}
	return next, nil
}

// ApplyDefinitionsTx is ApplyDefinitionsFrom in the caller's write
// transaction tx: a transport applies roles and the club structure
// together, all or nothing.
func (s *Service) ApplyDefinitionsTx(ctx context.Context, tx *sql.Tx, by audit.Actor, origin Origin, changes []Change) error {
	next, err := s.checkChanges(by, changes)
	if err != nil {
		return err
	}
	if err := s.applyIn(ctx, tx, by, origin, next); err != nil {
		return fmt.Errorf("roles: apply definitions: %w", err)
	}
	return nil
}

func (s *Service) applyIn(ctx context.Context, tx *sql.Tx, by audit.Actor, origin Origin, next []Change) error {
	g, err := s.grantsOf(ctx, tx, by)
	if err != nil {
		return err
	}
	for _, c := range next {
		if c.Create {
			err = s.createIn(ctx, tx, by, origin, g, c)
		} else {
			err = s.updateIn(ctx, tx, by, origin, g, c)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", c.ID, err)
		}
	}
	return s.changed(ctx, tx, by)
}

func (s *Service) createIn(ctx context.Context, tx *sql.Tx, by audit.Actor, origin Origin, g grants, c Change) error {
	if !g.mayManage(Role{ID: c.ID, Rights: c.Rights}) {
		return access.ErrForbidden
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM roles WHERE id = ?)`, c.ID).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return ErrChanged
	}
	ts := s.timestamp()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES (?, ?, 0, ?, ?)`, c.ID, c.Name, ts, ts); err != nil {
		return err
	}
	if err := s.record(ctx, tx, by, ActionCreate, roleTarget(c.ID), origin.details(nil)); err != nil {
		return err
	}
	return s.changeRightsFrom(ctx, tx, by, origin, c.ID, c.Rights, nil)
}

func (s *Service) updateIn(ctx context.Context, tx *sql.Tx, by audit.Actor, origin Origin, g grants, c Change) error {
	role, err := getRole(ctx, tx, c.ID)
	switch {
	case errors.Is(err, ErrNotFound):
		return ErrChanged
	case err != nil:
		return err
	case role.Builtin || role.Name != c.FromName || !slices.Equal(role.Rights, c.FromRights):
		return ErrChanged
	case !g.mayManage(role) || !g.mayManage(Role{ID: c.ID, Rights: c.Rights}):
		return access.ErrForbidden
	}
	if role.Name == c.Name && slices.Equal(role.Rights, c.Rights) {
		return nil
	}
	if sensitive := addedSensitive(c.Rights, role.Rights); len(sensitive) > 0 {
		ruleGroups, err := ruleGroupsOf(ctx, tx, c.ID)
		if err != nil {
			return err
		}
		switch {
		case len(ruleGroups) == 0:
		case c.ConfirmReach == nil:
			return &ValidationError{Fields: map[string]string{"rights": CodeConfirmationRequired}}
		default:
			all, err := groupsOf(ctx, tx, c.ID)
			if err != nil {
				return err
			}
			if err := s.confirmReach(ctx, tx, all, sensitive, c.ConfirmReach); err != nil {
				return err
			}
		}
	}
	if role.Name != c.Name {
		if _, err := tx.ExecContext(ctx, `UPDATE roles SET name = ? WHERE id = ?`, c.Name, c.ID); err != nil {
			return err
		}
		if err := s.record(ctx, tx, by, ActionRename, roleTarget(c.ID), origin.details(nil)); err != nil {
			return err
		}
	}
	if err := s.changeRightsFrom(ctx, tx, by, origin, c.ID, c.Rights, role.Rights); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE roles SET updated_at = ? WHERE id = ?`, s.timestamp(), c.ID)
	return err
}

// HolderCounts returns for every role with at least one holder the number
// of principals holding it, directly or through a group today, each once;
// never who they are.
func (s *Service) HolderCounts(ctx context.Context) (map[string]int, error) {
	db := s.st.DB()
	holders, err := s.groupHolders(ctx, db, nil)
	if err != nil {
		return nil, fmt.Errorf("roles: holder counts: %w", err)
	}
	rows, err := db.QueryContext(ctx, `SELECT role_id, principal_id FROM role_assignments`)
	if err != nil {
		return nil, fmt.Errorf("roles: holder counts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var role, principal string
		if err := rows.Scan(&role, &principal); err != nil {
			return nil, fmt.Errorf("roles: holder counts: %w", err)
		}
		if holders[role] == nil {
			holders[role] = map[string]bool{}
		}
		holders[role][principal] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("roles: holder counts: %w", err)
	}
	out := make(map[string]int, len(holders))
	for role, ps := range holders {
		out[role] = len(ps)
	}
	return out, nil
}

// DeleteRole deletes a role together with its rights and assignments and
// records a role.unassign with reason ReasonRoleDeleted for each holder
// and a role.scope_unassign with that reason for each assignment with a
// scope.
func (s *Service) DeleteRole(ctx context.Context, by audit.Actor, id string) error {
	if err := checkActor(by); err != nil {
		return err
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := s.loadForChange(ctx, tx, by, id); err != nil {
			return err
		}
		holders, err := principalsOf(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.recordRoleDeleted(ctx, tx, by, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM roles WHERE id = ?`, id); err != nil {
			return err
		}
		// One entry per holder, so that an access request (GDPR Art. 15)
		// shows the end of the assignment.
		for _, p := range holders {
			if err := s.record(ctx, tx, by, ActionUnassign, principalTarget(p),
				map[string]string{"role": id, "reason": ReasonRoleDeleted}); err != nil {
				return err
			}
		}
		if err := s.record(ctx, tx, by, ActionDelete, roleTarget(id), map[string]string{"assignments": strconv.Itoa(len(holders))}); err != nil {
			return err
		}
		return s.changed(ctx, tx, by)
	})
	if err != nil {
		return fmt.Errorf("roles: delete: %w", err)
	}
	return nil
}

// Assign gives principalID the role without any rights check, for the
// initial setup by the core. The audit log names the actor system/roles.
// Like AssignAs it fails with a ValidationError (CodeUnknownAccount) if
// principalID is not an account.
func (s *Service) Assign(ctx context.Context, principalID, role string) error {
	return s.assign(ctx, systemActor, principalID, role, false)
}

// AssignAs gives principalID the role on behalf of by. Assigning a role
// the principal already holds changes nothing. principalID must be an
// account (CodeUnknownAccount), not locked (CodeAccountDisabled) and its
// member must have no leaving date (CodeMemberLeaving); that is checked
// after the rights of by, so an actor who may not assign the role does not
// learn which accounts exist.
func (s *Service) AssignAs(ctx context.Context, by audit.Actor, principalID, role string) error {
	if err := checkActor(by); err != nil {
		return err
	}
	return s.assign(ctx, by, principalID, role, true)
}

func (s *Service) assign(ctx context.Context, by audit.Actor, principalID, roleID string, check bool) error {
	if !validPrincipal(principalID) {
		return invalidPrincipal()
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		role, err := getRole(ctx, tx, roleID)
		if err != nil {
			return err
		}
		if check {
			if err := s.mayManage(ctx, tx, by, role); err != nil {
				return err
			}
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
		res, err := tx.ExecContext(ctx,
			`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, ?, ?)
			 ON CONFLICT (principal_id, role_id) DO NOTHING`,
			principalID, roleID, s.timestamp())
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		return s.record(ctx, tx, by, ActionAssign, principalTarget(principalID), map[string]string{"role": roleID})
	})
	if err != nil {
		return fmt.Errorf("roles: assign: %w", err)
	}
	return nil
}

// MayAssign checks, without changing anything, that by may assign each of
// the roles under the escalation rules (as AssignAs would): it returns
// ErrNotFound for an unknown role and access.ErrForbidden for one by may
// not assign. Used before an account is unlocked with its earlier roles.
func (s *Service) MayAssign(ctx context.Context, by audit.Actor, roleIDs []string) error {
	if err := checkActor(by); err != nil {
		return err
	}
	if len(roleIDs) == 0 {
		return nil
	}
	return s.st.Tx(ctx, func(tx *sql.Tx) error {
		return s.MayAssignTx(ctx, tx, by, roleIDs)
	})
}

// UnassignAs withdraws the role from principalID on behalf of by.
// Withdrawing a role the principal does not hold changes nothing.
// principalID need not be an account, so assignments left from older
// databases can be withdrawn.
func (s *Service) UnassignAs(ctx context.Context, by audit.Actor, principalID, roleID string) error {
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
		var held bool
		if err := tx.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM role_assignments WHERE principal_id = ? AND role_id = ?)`,
			principalID, roleID).Scan(&held); err != nil {
			return err
		}
		if !held {
			return nil
		}
		if roleID == AdminRole {
			if err := keepAnAdmin(ctx, tx, principalID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM role_assignments WHERE principal_id = ? AND role_id = ?`, principalID, roleID); err != nil {
			return err
		}
		if err := s.record(ctx, tx, by, ActionUnassign, principalTarget(principalID), map[string]string{"role": roleID}); err != nil {
			return err
		}
		return s.changed(ctx, tx, by)
	})
	if err != nil {
		return fmt.Errorf("roles: unassign: %w", err)
	}
	return nil
}

// RemovePrincipal withdraws all roles of principalID, those with a scope
// included, e.g. when the account is deleted (GDPR Art. 17). A principal acting on itself and the
// system need no rights; anyone else must be allowed to withdraw each of
// the roles. The last admin account is never removed. Like UnassignAs it
// accepts principals without an account.
func (s *Service) RemovePrincipal(ctx context.Context, by audit.Actor, principalID string) error {
	if err := checkActor(by); err != nil {
		return err
	}
	if !validPrincipal(principalID) {
		return invalidPrincipal()
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		held, err := s.mayRemove(ctx, tx, by, principalID)
		if err != nil {
			return err
		}
		scoped, err := s.removeScoped(ctx, tx, by, principalID)
		if err != nil {
			return err
		}
		if len(held) == 0 && scoped == 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM role_assignments WHERE principal_id = ?`, principalID); err != nil {
			return err
		}
		for _, r := range held {
			if err := s.record(ctx, tx, by, ActionUnassign, principalTarget(principalID), map[string]string{"role": r.ID}); err != nil {
				return err
			}
		}
		return s.changed(ctx, tx, by)
	})
	if err != nil {
		return fmt.Errorf("roles: remove principal: %w", err)
	}
	return nil
}

// MayRemove checks, without changing anything, that RemovePrincipal on
// behalf of by would pass its rules now: it returns access.ErrForbidden for
// a role by may not withdraw and ErrLastAdmin for the last admin account.
// Used before the roles of an account are remembered for a lock.
func (s *Service) MayRemove(ctx context.Context, by audit.Actor, principalID string) error {
	if err := checkActor(by); err != nil {
		return err
	}
	if !validPrincipal(principalID) {
		return invalidPrincipal()
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		_, err := s.mayRemove(ctx, tx, by, principalID)
		return err
	})
	if err != nil {
		return fmt.Errorf("roles: may remove: %w", err)
	}
	return nil
}

// mayRemove returns the direct roles of principalID after checking the
// rules of RemovePrincipal: a principal acting on itself and the system
// need no rights, anyone else must be allowed to manage every role the
// principal holds today, also those through groups and with a scope
// (locking or deleting the account ends them as well), and the last admin
// account keeps its role.
func (s *Service) mayRemove(ctx context.Context, tx *sql.Tx, by audit.Actor, principalID string) ([]Role, error) {
	effective, err := s.rolesWithOrigins(ctx, tx, principalID)
	if err != nil {
		return nil, err
	}
	scoped, err := scopedRolesOf(ctx, tx, principalID)
	if err != nil {
		return nil, err
	}
	if len(effective) == 0 && len(scoped) == 0 {
		return nil, nil
	}
	self := by.Type == audit.ActorSystem || (by.Type == audit.ActorUser && by.ID == principalID)
	if !self {
		g, err := s.grantsOf(ctx, tx, by)
		if err != nil {
			return nil, err
		}
		for _, r := range effective {
			if !g.mayManage(r.Role) {
				return nil, access.ErrForbidden
			}
		}
		for _, r := range scoped {
			if !g.mayManage(r) {
				return nil, access.ErrForbidden
			}
		}
	}
	held, err := listRoles(ctx, tx, principalID)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(held, func(r Role) bool { return r.ID == AdminRole }) {
		if err := keepAnAdmin(ctx, tx, principalID); err != nil {
			return nil, err
		}
	}
	return held, nil
}

// loadForChange returns the role id if it exists, is not built in and by
// may manage it.
func (s *Service) loadForChange(ctx context.Context, tx *sql.Tx, by audit.Actor, id string) (Role, error) {
	role, err := getRole(ctx, tx, id)
	if err != nil {
		return Role{}, err
	}
	if role.Builtin {
		return Role{}, ErrBuiltin
	}
	if err := s.mayManage(ctx, tx, by, role); err != nil {
		return Role{}, err
	}
	return role, nil
}

func (s *Service) mayManage(ctx context.Context, tx *sql.Tx, by audit.Actor, role Role) error {
	g, err := s.grantsOf(ctx, tx, by)
	if err != nil {
		return err
	}
	if !g.mayManage(role) {
		return access.ErrForbidden
	}
	return nil
}

// changeRights stores the difference between old and next (both sorted)
// and records one audit entry per granted or revoked right.
func (s *Service) changeRights(ctx context.Context, tx *sql.Tx, by audit.Actor, id string, next, old []access.Right) error {
	return s.changeRightsFrom(ctx, tx, by, Origin{}, id, next, old)
}

// changeRightsFrom is changeRights whose audit entries name origin.
func (s *Service) changeRightsFrom(ctx context.Context, tx *sql.Tx, by audit.Actor, origin Origin, id string, next, old []access.Right) error {
	if err := checkScopedRights(ctx, tx, id, next, old); err != nil {
		return err
	}
	for _, r := range old {
		if slices.Contains(next, r) {
			continue
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM role_rights WHERE role_id = ? AND "right" = ?`, id, string(r)); err != nil {
			return err
		}
		if err := s.record(ctx, tx, by, ActionRightRevoke, roleTarget(id), origin.details(map[string]string{"right": string(r)})); err != nil {
			return err
		}
	}
	for _, r := range next {
		if slices.Contains(old, r) {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO role_rights (role_id, "right") VALUES (?, ?)`, id, string(r)); err != nil {
			return err
		}
		if err := s.record(ctx, tx, by, ActionRightGrant, roleTarget(id), origin.details(map[string]string{"right": string(r)})); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) record(ctx context.Context, tx *sql.Tx, by audit.Actor, action string, target audit.Target, details map[string]string) error {
	_, err := s.log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: action, Target: target, Details: details})
	return err
}

func roleTarget(id string) audit.Target { return audit.Target{Type: "role", ID: id} }

func principalTarget(id string) audit.Target { return audit.Target{Type: "principal", ID: id} }

// grants are the effective rights of an actor.
type grants struct {
	admin  bool
	rights map[access.Right]bool
}

// mayManage applies the escalation rules: admin may manage every role;
// everyone else needs access.RolesWrite (also checked by the handler; here
// as defence in depth) and may only manage roles other than the built-in
// ones whose stored rights they all hold.
func (g grants) mayManage(r Role) bool {
	if g.admin {
		return true
	}
	if !g.rights[access.RolesWrite] || r.Builtin || r.ID == AdminRole {
		return false
	}
	for _, right := range r.Rights {
		if !g.rights[right] {
			return false
		}
	}
	return true
}

// Grants are the effective rights of an actor, to tell ahead whether the
// escalation rules let it manage a role (Service.Grants).
type Grants struct{ g grants }

// MayManage reports whether the actor may create or change a role with
// the rights of r: the rule of every role change, applied to r as given.
func (g Grants) MayManage(r Role) bool { return g.g.mayManage(r) }

// Grants returns the effective rights of by. They can change right after;
// a change checks them again in its transaction.
func (s *Service) Grants(ctx context.Context, by audit.Actor) (Grants, error) {
	var out Grants
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		g, err := s.grantsOf(ctx, tx, by)
		out = Grants{g}
		return err
	})
	if err != nil {
		return Grants{}, fmt.Errorf("roles: grants: %w", err)
	}
	return out, nil
}

// grantsOf loads the effective rights of by: those of the roles it holds
// today, directly and through groups. Only users hold roles; other actors
// hold no rights.
func (s *Service) grantsOf(ctx context.Context, tx *sql.Tx, by audit.Actor) (grants, error) {
	g := grants{rights: map[access.Right]bool{}}
	if by.Type != audit.ActorUser || !validPrincipal(by.ID) {
		return g, nil
	}
	held, err := s.effectiveRoles(ctx, tx, by.ID)
	if err != nil || len(held) == 0 {
		return g, err
	}
	ids := make([]string, 0, len(held))
	for _, h := range held {
		if h.ID == AdminRole {
			g.admin = true
		}
		ids = append(ids, h.ID)
	}
	list, err := json.Marshal(ids)
	if err != nil {
		return grants{}, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT "right" FROM role_rights WHERE role_id IN (SELECT value FROM json_each(?))`, string(list))
	if err != nil {
		return grants{}, err
	}
	rights, err := scanStrings(rows)
	if err != nil {
		return grants{}, err
	}
	cat := s.Catalog()
	for _, right := range rights {
		if r := access.Right(right); cat.Has(r) {
			g.rights[r] = true
		}
	}
	return g, nil
}

// keepAnAdmin fails with ErrLastAdmin before principalID loses AdminRole
// if principalID is the only effective administrator (view
// effective_admins, migration 0036), if principalID is an account and
// fewer than two accounts hold AdminRole, or if fewer than two principals
// hold it at all. The rules mirror the triggers
// role_assignments_keep_effective_admin, role_assignments_keep_account_admin
// and role_assignments_keep_admin, so no trigger fails a call with a raw
// database error.
func keepAnAdmin(ctx context.Context, tx *sql.Tx, principalID string) error {
	last, err := lastEffectiveAdmin(ctx, tx, principalID)
	if err != nil {
		return err
	}
	if last {
		return ErrLastAdmin
	}
	var account bool
	var accounts, all int
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM accounts WHERE id = ?),
			(SELECT COUNT(*) FROM role_assignments a JOIN accounts c ON c.id = a.principal_id WHERE a.role_id = ?),
			(SELECT COUNT(*) FROM role_assignments WHERE role_id = ?)`,
		principalID, AdminRole, AdminRole).Scan(&account, &accounts, &all); err != nil {
		return err
	}
	if (account && accounts < 2) || all < 2 {
		return ErrLastAdmin
	}
	return nil
}

// LastEffectiveAdmin reports whether the account accountID is the only
// effective administrator (view effective_admins): an active account
// holding AdminRole whose member, if any, has no leaving date. The leave
// guard in vos-core asks it before a leaving date is recorded.
func (s *Service) LastEffectiveAdmin(ctx context.Context, accountID string) (bool, error) {
	last, err := lastEffectiveAdmin(ctx, s.st.DB(), accountID)
	if err != nil {
		return false, fmt.Errorf("roles: last effective admin: %w", err)
	}
	return last, nil
}

func lastEffectiveAdmin(ctx context.Context, q Querier, accountID string) (bool, error) {
	var last bool
	err := q.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM effective_admins WHERE account_id = ?)
			AND NOT EXISTS (SELECT 1 FROM effective_admins WHERE account_id IS NOT ?)`,
		accountID, accountID).Scan(&last)
	return last, err
}

// accountInfo is what assign needs to know about a principal's account.
type accountInfo struct {
	exists   bool
	disabled bool // locked
	leaving  bool // the member has a leaving date, past, today or future
	guest    bool // a guest account, which never gets a role (migration 0042)
}

// accountState reads the account principalID. Only the columns id,
// disabled_at, member_id and kind of accounts (package auth) and id and left_on
// of members (package members) are used; the id never changes (see
// store/doc.go and the trigger accounts_id_fixed). A locked account gets
// no role (trigger role_assignments_no_disabled_account, 0009), nor does
// one whose member is leaving (role_assignments_no_leaving_member, 0026)
// or a guest (role_assignments_no_guest, 0042).
func accountState(ctx context.Context, q Querier, principalID string) (accountInfo, error) {
	a := accountInfo{exists: true}
	err := q.QueryRowContext(ctx,
		`SELECT a.disabled_at IS NOT NULL,
			EXISTS (SELECT 1 FROM members m WHERE m.id = a.member_id AND m.left_on IS NOT NULL),
			a.kind = 'guest'
		 FROM accounts a WHERE a.id = ?`, principalID).Scan(&a.disabled, &a.leaving, &a.guest)
	if errors.Is(err, sql.ErrNoRows) {
		return accountInfo{}, nil
	}
	if err != nil {
		return accountInfo{}, err
	}
	return a, nil
}

const selectRole = `SELECT id, name, builtin, created_at, updated_at FROM roles`

func getRole(ctx context.Context, q Querier, id string) (Role, error) {
	if !roleIDPattern.MatchString(id) {
		return Role{}, ErrNotFound
	}
	rows, err := q.QueryContext(ctx, selectRole+` WHERE id = ?`, id)
	if err != nil {
		return Role{}, err
	}
	rs, err := scanRoles(rows)
	if err != nil {
		return Role{}, err
	}
	if len(rs) == 0 {
		return Role{}, ErrNotFound
	}
	if err := attachRights(ctx, q, rs, `WHERE role_id = ?`, id); err != nil {
		return Role{}, err
	}
	return rs[0], nil
}

// listRoles returns all roles, or only those of principal if it is set.
func listRoles(ctx context.Context, q Querier, principal string) ([]Role, error) {
	query, rightsWhere, args := selectRole, "", []any{}
	if principal != "" {
		const held = `(SELECT role_id FROM role_assignments WHERE principal_id = ?)`
		query += ` WHERE id IN ` + held
		rightsWhere = `WHERE role_id IN ` + held
		args = append(args, principal)
	}
	rows, err := q.QueryContext(ctx, query+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	rs, err := scanRoles(rows)
	if err != nil {
		return nil, err
	}
	if err := attachRights(ctx, q, rs, rightsWhere, args...); err != nil {
		return nil, err
	}
	return rs, nil
}

func scanRoles(rows *sql.Rows) ([]Role, error) {
	defer rows.Close()
	out := []Role{}
	for rows.Next() {
		var r Role
		var builtin int
		var created, updated string
		if err := rows.Scan(&r.ID, &r.Name, &builtin, &created, &updated); err != nil {
			return nil, err
		}
		r.Builtin = builtin == 1
		r.Rights = []access.Right{}
		var err error
		if r.CreatedAt, err = time.Parse(time.RFC3339, created); err != nil {
			return nil, fmt.Errorf("role %s: created_at: %w", r.ID, err)
		}
		if r.UpdatedAt, err = time.Parse(time.RFC3339, updated); err != nil {
			return nil, fmt.Errorf("role %s: updated_at: %w", r.ID, err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// attachRights loads the rights of the roles in rs, selected from
// role_rights by where.
func attachRights(ctx context.Context, q Querier, rs []Role, where string, args ...any) error {
	if len(rs) == 0 {
		return nil
	}
	rows, err := q.QueryContext(ctx, `SELECT role_id, "right" FROM role_rights `+where+` ORDER BY role_id, "right"`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	idx := make(map[string]int, len(rs))
	for i, r := range rs {
		idx[r.ID] = i
	}
	for rows.Next() {
		var roleID, right string
		if err := rows.Scan(&roleID, &right); err != nil {
			return err
		}
		if i, ok := idx[roleID]; ok {
			rs[i].Rights = append(rs[i].Rights, access.Right(right))
		}
	}
	return rows.Err()
}

func checkActor(by audit.Actor) error {
	switch by.Type {
	case audit.ActorUser, audit.ActorModule, audit.ActorSystem:
	default:
		return errors.New("roles: unknown actor type")
	}
	if by.ID == "" {
		return errors.New("roles: actor id is empty")
	}
	return nil
}

func checkRoleID(fields map[string]string, id string) {
	switch {
	case id == "":
		fields["id"] = CodeRequired
	case !roleIDPattern.MatchString(id):
		fields["id"] = CodeInvalid
	case id == reservedID:
		fields["id"] = CodeReserved
	}
}

// checkName trims v and records a field code if it is invalid.
func checkName(fields map[string]string, v string) string {
	v = strings.TrimSpace(v)
	switch {
	case v == "":
		fields["name"] = CodeRequired
	case !utf8.ValidString(v) || strings.ContainsFunc(v, forbiddenRune):
		fields["name"] = CodeInvalidChars
	case utf8.RuneCountInString(v) > maxNameLen:
		fields["name"] = CodeTooLong
	}
	return v
}

// forbiddenRune rejects control characters, line and paragraph separators
// and invisible format characters, like the member register does. Joiners
// (U+200C, U+200D) stay allowed; some scripts need them.
func forbiddenRune(r rune) bool {
	switch {
	case r == '‌', r == '‍':
		return false
	case unicode.IsControl(r), unicode.In(r, unicode.Zl, unicode.Zp, unicode.Cf):
		return true
	}
	return false
}

func validPrincipal(id string) bool { return principalPattern.MatchString(id) }

func invalidPrincipal() error {
	return &ValidationError{Fields: map[string]string{"principal": CodeInvalid}}
}

// checkRights checks the rights next of a role whose stored rights are
// old (nil for a new role) for CreateRole, SetRights and
// ApplyDefinitionsFrom: every right is in the catalog or, for a stored
// role, was stored already (CodeUnknownRight), and next opens no gap of
// a prerequisite the role did not have (CodeMissingRequirement).
func checkRights(fields map[string]string, cat Catalog, next, old []access.Right) {
	for _, r := range next {
		if !cat.Has(r) && !slices.Contains(old, r) {
			fields["rights"] = CodeUnknownRight
			return
		}
	}
	if cat.missingRequirement(next, old) {
		fields["rights"] = CodeMissingRequirement
	}
}

// normRights returns the rights sorted and without duplicates.
func normRights(rights []access.Right) []access.Right {
	out := slices.Clone(rights)
	slices.Sort(out)
	out = slices.Compact(out)
	if out == nil {
		out = []access.Right{}
	}
	return out
}
