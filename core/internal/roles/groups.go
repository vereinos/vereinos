package roles

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

// Roles through groups (docs/konzept-vereinsstruktur.md, part 3): a role
// bound to a group (table role_group_assignments, migration 0044) is held
// by every eligible account whose member is in the group today. Eligible
// is a regular account that is not locked, whose member exists, is not
// erased and has not left by today; the leaving day is the first day
// without the role, as for direct roles. Guests and accounts without a
// member get roles only directly. Nothing of that is stored: every check
// computes it, with the groups of a member from the GroupResolver set with
// SetGroupRoles. "admin" never comes through a group (triggers of 0044),
// so the view effective_admins stays as it is.

// Origins of a held role (HeldRole.Origins).
const (
	// OriginDirect: the role is assigned to the account (role_assignments).
	OriginDirect = "direct"
	// OriginGroupPrefix is followed by the id of the group the role comes
	// through.
	OriginGroupPrefix = "group:"
)

// Audit actions of bindings; the target is the role, detail "group" the
// group id.
const (
	ActionGroupBind   = "role.group_bind"
	ActionGroupUnbind = "role.group_unbind"
)

// MaxGroupRoles is the most roles one group may give; group.delete lists
// them in its audit entry.
const MaxGroupRoles = 10

// Field codes of bindings and of role changes that need a confirmation.
const (
	// CodeTooMany: the group gives MaxGroupRoles roles already.
	CodeTooMany = "too_many"
	// CodeConfirmationRequired: a sensitive right would reach the holders
	// through a rule group; SetRightsConfirmed confirms that, and
	// ApplyDefinitions only with Change.ConfirmReach (a transport), never
	// for suggested roles.
	CodeConfirmationRequired = "confirmation_required"
)

var (
	// ErrAdminNotAllowed means "admin" cannot be bound to a group or
	// assigned with a scope: it is assigned only directly and club-wide
	// (HTTP 400 admin_not_allowed).
	ErrAdminNotAllowed = errors.New("roles: admin is assigned only directly and club-wide")
	// ErrGroupNotFound means there is no group with the given id.
	ErrGroupNotFound = errors.New("roles: group not found")
)

// ConfirmationError means a change gives a sensitive right
// (access.RolesWrite or core.accounts.*) through a rule group and needs the
// number of accounts it reaches as confirmation (HTTP 409
// confirmation_required with reach and rights). Rights are the sensitive
// rights that ask for it, sorted.
type ConfirmationError struct {
	Reach  int
	Rights []access.Right
}

func (e *ConfirmationError) Error() string {
	return fmt.Sprintf("roles: confirmation required for %d account(s)", e.Reach)
}

// Querier is *sql.DB or *sql.Tx.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// GroupResolver tells which members are in which group on a day (package
// groups, wired in vos-core so that roles does not import groups). Every
// method reads in q, the transaction of the check where there is one.
type GroupResolver interface {
	// GroupsOfMember returns the groups the member is in on day.
	GroupsOfMember(ctx context.Context, q Querier, memberID, day string) ([]string, error)
	// MembersOf returns the members of the group on day.
	MembersOf(ctx context.Context, q Querier, groupID, day string) ([]string, error)
	// MembersReached returns the members of the group on any day from day
	// on.
	MembersReached(ctx context.Context, q Querier, groupID, day string) ([]string, error)
}

// SetGroupRoles sets how roles learns the groups of members. Without it,
// roles come only directly. Call it before the service is used.
func (s *Service) SetGroupRoles(r GroupResolver) { s.groups = r }

// HeldRole is a role an account holds, with where it comes from: one of
// OriginDirect and OriginGroupPrefix+<group id> each, direct first, groups
// sorted.
type HeldRole struct {
	Role
	Origins []string
}

// heldRole is a held role by id only.
type heldRole struct {
	ID      string
	Origins []string
}

// today is the current date in the server's time zone, as members.Status.
func (s *Service) today() string { return s.now().Format(time.DateOnly) }

// eligibleMember is the condition "account a counts for group roles on
// the day ?" for an account a joined with its member m.
const eligibleMember = `a.kind = 'regular' AND a.disabled_at IS NULL AND a.member_erased_at IS NULL
	AND (m.left_on IS NULL OR m.left_on > ?)`

// effectiveRoles returns the roles principal holds today, directly and
// through groups, sorted by id. It is the one reader of the roles of an
// account: rights checks, escalation rules and the answers about own
// rights all go through it.
func (s *Service) effectiveRoles(ctx context.Context, q Querier, principal string) ([]heldRole, error) {
	origins := map[string][]string{}
	rows, err := q.QueryContext(ctx, `SELECT role_id FROM role_assignments WHERE principal_id = ?`, principal)
	if err != nil {
		return nil, err
	}
	direct, err := scanStrings(rows)
	if err != nil {
		return nil, err
	}
	for _, id := range direct {
		origins[id] = []string{OriginDirect}
	}
	viaGroups, err := s.groupRolesOf(ctx, q, principal)
	if err != nil {
		return nil, err
	}
	for id, groups := range viaGroups {
		for _, g := range groups {
			origins[id] = append(origins[id], OriginGroupPrefix+g)
		}
	}
	out := make([]heldRole, 0, len(origins))
	for _, id := range slices.Sorted(maps.Keys(origins)) {
		out = append(out, heldRole{ID: id, Origins: origins[id]})
	}
	return out, nil
}

// groupRolesOf returns per role the groups, sorted, through which the
// account principal holds it today; nil without a resolver, without any
// binding or for an account that is not eligible.
func (s *Service) groupRolesOf(ctx context.Context, q Querier, principal string) (map[string][]string, error) {
	if s.groups == nil {
		return nil, nil
	}
	bound, err := anyBinding(ctx, q)
	if err != nil || !bound {
		return nil, err
	}
	today := s.today()
	var member string
	err = q.QueryRowContext(ctx, `SELECT a.member_id FROM accounts a JOIN members m ON m.id = a.member_id
		WHERE a.id = ? AND `+eligibleMember, principal, today).Scan(&member)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	groups, err := s.groups.GroupsOfMember(ctx, q, member, today)
	if err != nil {
		return nil, fmt.Errorf("groups of member: %w", err)
	}
	if len(groups) == 0 {
		return nil, nil
	}
	list, err := json.Marshal(groups)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `SELECT role_id, group_id FROM role_group_assignments
		WHERE group_id IN (SELECT value FROM json_each(?)) AND role_id <> ? ORDER BY role_id, group_id`, string(list), AdminRole)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var role, group string
		if err := rows.Scan(&role, &group); err != nil {
			return nil, err
		}
		out[role] = append(out[role], group)
	}
	return out, rows.Err()
}

// anyBinding reports whether a role is bound to a group at all; without
// one, the roles of an account are its direct ones.
func anyBinding(ctx context.Context, q Querier) (bool, error) {
	var bound bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM role_group_assignments)`).Scan(&bound)
	return bound, err
}

// rolesWithOrigins returns the roles principal holds today with their
// rights and origins, sorted by id.
func (s *Service) rolesWithOrigins(ctx context.Context, q Querier, principal string) ([]HeldRole, error) {
	held, err := s.effectiveRoles(ctx, q, principal)
	if err != nil || len(held) == 0 {
		return []HeldRole{}, err
	}
	ids := make([]string, 0, len(held))
	origins := make(map[string][]string, len(held))
	for _, h := range held {
		ids = append(ids, h.ID)
		origins[h.ID] = h.Origins
	}
	rs, err := rolesByID(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	out := make([]HeldRole, 0, len(rs))
	for _, r := range rs {
		out = append(out, HeldRole{Role: r, Origins: origins[r.ID]})
	}
	return out, nil
}

// RolesWithOrigins returns the roles principalID holds today, directly
// and through groups, with where each comes from, sorted by id.
func (s *Service) RolesWithOrigins(ctx context.Context, principalID string) ([]HeldRole, error) {
	if !validPrincipal(principalID) {
		return nil, invalidPrincipal()
	}
	out, err := s.rolesWithOrigins(ctx, s.st.DB(), principalID)
	if err != nil {
		return nil, fmt.Errorf("roles: roles of principal: %w", err)
	}
	return out, nil
}

// rolesByID returns the roles ids with their rights, sorted by id; ids
// without a role are left out.
func rolesByID(ctx context.Context, q Querier, ids []string) ([]Role, error) {
	list, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	const in = `(SELECT value FROM json_each(?))`
	rows, err := q.QueryContext(ctx, selectRole+` WHERE id IN `+in+` ORDER BY id`, string(list))
	if err != nil {
		return nil, err
	}
	rs, err := scanRoles(rows)
	if err != nil {
		return nil, err
	}
	if err := attachRights(ctx, q, rs, `WHERE role_id IN `+in, string(list)); err != nil {
		return nil, err
	}
	return rs, nil
}

// groupHolders returns per role the eligible accounts holding it through
// a group today, for the roles only unless roleIDs is nil.
func (s *Service) groupHolders(ctx context.Context, q Querier, roleIDs []string) (map[string]map[string]bool, error) {
	via, err := s.groupHoldersVia(ctx, q, roleIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]bool, len(via))
	for role, accounts := range via {
		out[role] = make(map[string]bool, len(accounts))
		for acc := range accounts {
			out[role][acc] = true
		}
	}
	return out, nil
}

// groupHoldersVia returns per role and eligible account the groups,
// sorted, through which the account holds the role today, for the roles
// only unless roleIDs is nil.
func (s *Service) groupHoldersVia(ctx context.Context, q Querier, roleIDs []string) (map[string]map[string][]string, error) {
	out := map[string]map[string][]string{}
	if s.groups == nil {
		return out, nil
	}
	query := `SELECT role_id, group_id FROM role_group_assignments WHERE role_id <> ?`
	args := []any{AdminRole}
	if roleIDs != nil {
		list, err := json.Marshal(roleIDs)
		if err != nil {
			return nil, err
		}
		query += ` AND role_id IN (SELECT value FROM json_each(?))`
		args = append(args, string(list))
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	rolesOf := map[string][]string{}
	for rows.Next() {
		var role, group string
		if err := rows.Scan(&role, &group); err != nil {
			rows.Close()
			return nil, err
		}
		rolesOf[group] = append(rolesOf[group], role)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(rolesOf) == 0 {
		return out, nil
	}
	today := s.today()
	accounts, err := eligibleAccounts(ctx, q, today)
	if err != nil {
		return nil, err
	}
	for _, group := range slices.Sorted(maps.Keys(rolesOf)) {
		members, err := s.groups.MembersOf(ctx, q, group, today)
		if err != nil {
			return nil, fmt.Errorf("members of group: %w", err)
		}
		for _, m := range members {
			acc, ok := accounts[m]
			if !ok {
				continue
			}
			for _, role := range rolesOf[group] {
				if out[role] == nil {
					out[role] = map[string][]string{}
				}
				out[role][acc] = append(out[role][acc], group)
			}
		}
	}
	return out, nil
}

// eligibleAccounts returns per member the account that counts for group
// roles on day.
func eligibleAccounts(ctx context.Context, q Querier, day string) (map[string]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT a.member_id, a.id FROM accounts a JOIN members m ON m.id = a.member_id
		WHERE `+eligibleMember, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var member, account string
		if err := rows.Scan(&member, &account); err != nil {
			return nil, err
		}
		out[member] = account
	}
	return out, rows.Err()
}

// GroupHolders returns per role the accounts holding it through a group
// today, sorted; roles without any are left out. The role directory for
// modules (package roledir) adds them to the direct holders.
func (s *Service) GroupHolders(ctx context.Context) (map[string][]string, error) {
	h, err := s.groupHolders(ctx, s.st.DB(), nil)
	if err != nil {
		return nil, fmt.Errorf("roles: group holders: %w", err)
	}
	out := make(map[string][]string, len(h))
	for role, accounts := range h {
		out[role] = slices.Sorted(maps.Keys(accounts))
	}
	return out, nil
}

// Holder is an account holding a role without a scope today, with where
// it comes from as in HeldRole.
type Holder struct {
	Principal string
	Role      string
	Origins   []string
}

// Holders returns every role held without a scope today, directly or
// through a group (only eligible accounts, as GroupHolders), sorted by
// principal and role, and every assignment with a scope, for the list of
// people. The number of queries does not grow with the number of accounts.
func (s *Service) Holders(ctx context.Context) ([]Holder, []ScopedAssignment, error) {
	db := s.st.DB()
	rows, err := db.QueryContext(ctx, `SELECT principal_id, role_id FROM role_assignments`)
	if err != nil {
		return nil, nil, fmt.Errorf("roles: holders: %w", err)
	}
	origins := map[[2]string][]string{}
	for rows.Next() {
		var principal, role string
		if err := rows.Scan(&principal, &role); err != nil {
			rows.Close()
			return nil, nil, fmt.Errorf("roles: holders: %w", err)
		}
		origins[[2]string{principal, role}] = []string{OriginDirect}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("roles: holders: %w", err)
	}
	via, err := s.groupHoldersVia(ctx, db, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("roles: holders: %w", err)
	}
	for role, accounts := range via {
		for acc, groups := range accounts {
			key := [2]string{acc, role}
			for _, g := range groups {
				origins[key] = append(origins[key], OriginGroupPrefix+g)
			}
		}
	}
	holders := make([]Holder, 0, len(origins))
	for key, o := range origins {
		holders = append(holders, Holder{Principal: key[0], Role: key[1], Origins: o})
	}
	slices.SortFunc(holders, func(a, b Holder) int {
		return cmp.Or(cmp.Compare(a.Principal, b.Principal), cmp.Compare(a.Role, b.Role))
	})
	scoped, err := scopedWhere(ctx, db, `1 = 1`)
	if err != nil {
		return nil, nil, fmt.Errorf("roles: holders: %w", err)
	}
	return holders, scoped, nil
}

// GroupBinding is a group a role is bound to: its kind ("manual" or
// "rule") and its reach, the number of eligible accounts whose member is
// in the group today or will be on a later day.
type GroupBinding struct {
	GroupID string
	Kind    string
	Reach   int
}

// GroupsOfRole returns the groups the role id is bound to, sorted by
// group id; ErrNotFound if there is no such role.
func (s *Service) GroupsOfRole(ctx context.Context, id string) ([]GroupBinding, error) {
	var out []GroupBinding
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := getRole(ctx, tx, id); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT b.group_id, g.kind FROM role_group_assignments b JOIN groups g ON g.id = b.group_id
			WHERE b.role_id = ? ORDER BY b.group_id`, id)
		if err != nil {
			return err
		}
		out = []GroupBinding{}
		for rows.Next() {
			var b GroupBinding
			if err := rows.Scan(&b.GroupID, &b.Kind); err != nil {
				rows.Close()
				return err
			}
			out = append(out, b)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for i := range out {
			reached, err := s.reachOf(ctx, tx, []string{out[i].GroupID})
			if err != nil {
				return err
			}
			out[i].Reach = len(reached)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("roles: groups of role: %w", err)
	}
	return out, nil
}

// reachOf returns the eligible accounts whose member is in one of groups
// today or on a later day. Eligible is judged today: an account locked
// today reaches nothing until it is unlocked, which checks again.
func (s *Service) reachOf(ctx context.Context, q Querier, groups []string) (map[string]bool, error) {
	out := map[string]bool{}
	if s.groups == nil || len(groups) == 0 {
		return out, nil
	}
	today := s.today()
	accounts, err := eligibleAccounts(ctx, q, today)
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		members, err := s.groups.MembersReached(ctx, q, g, today)
		if err != nil {
			return nil, fmt.Errorf("members reached by group: %w", err)
		}
		for _, m := range members {
			if acc, ok := accounts[m]; ok {
				out[acc] = true
			}
		}
	}
	return out, nil
}

// Today is the current date in the server's time zone, the day from which
// a reach counts.
func (s *Service) Today() string { return s.today() }

// ReachIn returns the reach of groups as BindGroup and SetRightsConfirmed
// count it, read in q (*sql.DB or *sql.Tx): the number of eligible
// accounts whose member is in one of the groups today or on a later day.
func (s *Service) ReachIn(ctx context.Context, q Querier, groups []string) (int, error) {
	reached, err := s.reachOf(ctx, q, groups)
	if err != nil {
		return 0, fmt.Errorf("roles: reach: %w", err)
	}
	return len(reached), nil
}

// ReachOfMembers returns the number of distinct eligible accounts of
// members, read in q, as ReachIn counts the members of a group: for a
// group as a plan will leave it, whose members the caller computes.
func (s *Service) ReachOfMembers(ctx context.Context, q Querier, members []string) (int, error) {
	if len(members) == 0 {
		return 0, nil
	}
	accounts, err := eligibleAccounts(ctx, q, s.today())
	if err != nil {
		return 0, fmt.Errorf("roles: reach: %w", err)
	}
	reached := map[string]bool{}
	for _, m := range members {
		if acc, ok := accounts[m]; ok {
			reached[acc] = true
		}
	}
	return len(reached), nil
}

// groupKind returns the kind of the group id; ErrGroupNotFound if there
// is none. It reads id and kind of groups (package groups).
func groupKind(ctx context.Context, q Querier, id string) (string, error) {
	var kind string
	err := q.QueryRowContext(ctx, `SELECT kind FROM groups WHERE id = ?`, id).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrGroupNotFound
	}
	return kind, err
}

// ruleGroupsOf returns the rule groups the role id is bound to.
func ruleGroupsOf(ctx context.Context, q Querier, id string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT b.group_id FROM role_group_assignments b JOIN groups g ON g.id = b.group_id
		WHERE b.role_id = ? AND g.kind = 'rule' ORDER BY b.group_id`, id)
	if err != nil {
		return nil, err
	}
	return scanStrings(rows)
}

// groupsOf returns all groups the role id is bound to.
func groupsOf(ctx context.Context, q Querier, id string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT group_id FROM role_group_assignments WHERE role_id = ? ORDER BY group_id`, id)
	if err != nil {
		return nil, err
	}
	return scanStrings(rows)
}

// Sensitive reports whether a right lets its holder hand out rights or
// take over accounts: access.RolesWrite and every core.accounts.* right.
// Such a right reaches holders through a rule group only with a confirmed
// reach.
func Sensitive(r access.Right) bool {
	return r == access.RolesWrite || strings.HasPrefix(string(r), "core.accounts.")
}

// confirmReach returns a ConfirmationError for the sensitive rights
// unless confirm equals the reach of groups.
func (s *Service) confirmReach(ctx context.Context, q Querier, groups []string, sensitive []access.Right, confirm *int) error {
	reached, err := s.reachOf(ctx, q, groups)
	if err != nil {
		return err
	}
	if confirm == nil || *confirm != len(reached) {
		return &ConfirmationError{Reach: len(reached), Rights: sensitive}
	}
	return nil
}

// addedSensitive returns the sensitive rights in next that old does not
// hold, sorted.
func addedSensitive(next, old []access.Right) []access.Right {
	var out []access.Right
	for _, r := range next {
		if Sensitive(r) && !slices.Contains(old, r) {
			out = append(out, r)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// BindGroup binds the role roleID to the group groupID on behalf of by:
// every eligible account whose member is in the group holds the role from
// then on. by must be allowed to assign the role (escalation rules, as
// AssignAs). "admin" is never bound (ErrAdminNotAllowed). A role with a
// sensitive right (Sensitive) is bound to a rule group only when
// confirmReach equals the reach of the group (ConfirmationError
// otherwise): the rule can grow without anyone choosing a person. A group
// gives at most MaxGroupRoles roles. Binding again changes nothing.
// Records role.group_bind.
func (s *Service) BindGroup(ctx context.Context, by audit.Actor, roleID, groupID string, confirmReach *int) error {
	if err := checkActor(by); err != nil {
		return err
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error { return s.bindIn(ctx, tx, by, Origin{}, roleID, groupID, confirmReach) })
	if err != nil {
		return fmt.Errorf("roles: bind group: %w", err)
	}
	return nil
}

// BindGroupTx is BindGroup in the caller's write transaction tx, with
// origin in the details of its audit entry (a transport).
func (s *Service) BindGroupTx(ctx context.Context, tx *sql.Tx, by audit.Actor, origin Origin, roleID, groupID string, confirmReach *int) error {
	if err := checkActor(by); err != nil {
		return err
	}
	if err := s.bindIn(ctx, tx, by, origin, roleID, groupID, confirmReach); err != nil {
		return fmt.Errorf("roles: bind group: %w", err)
	}
	return nil
}

func (s *Service) bindIn(ctx context.Context, tx *sql.Tx, by audit.Actor, origin Origin, roleID, groupID string, confirmReach *int) error {
	role, err := getRole(ctx, tx, roleID)
	if err != nil {
		return err
	}
	if role.ID == AdminRole {
		return ErrAdminNotAllowed
	}
	if err := s.mayManage(ctx, tx, by, role); err != nil {
		return err
	}
	kind, err := groupKind(ctx, tx, groupID)
	if err != nil {
		return err
	}
	var bound bool
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT
			EXISTS (SELECT 1 FROM role_group_assignments WHERE role_id = ? AND group_id = ?),
			(SELECT COUNT(*) FROM role_group_assignments WHERE group_id = ?)`,
		roleID, groupID, groupID).Scan(&bound, &n); err != nil {
		return err
	}
	if bound {
		return nil
	}
	if n >= MaxGroupRoles {
		return &ValidationError{Fields: map[string]string{"group": CodeTooMany}}
	}
	if sensitive := addedSensitive(role.Rights, nil); kind == "rule" && len(sensitive) > 0 {
		if err := s.confirmReach(ctx, tx, []string{groupID}, sensitive, confirmReach); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO role_group_assignments (role_id, group_id, created_at) VALUES (?, ?, ?)`,
		roleID, groupID, s.timestamp()); err != nil {
		return err
	}
	return s.record(ctx, tx, by, ActionGroupBind, roleTarget(roleID), origin.details(map[string]string{"group": groupID}))
}

// UnbindGroup removes the binding of the role roleID to the group groupID
// on behalf of by, under the rules of UnassignAs. Removing a binding that
// does not exist changes nothing. Records role.group_unbind.
func (s *Service) UnbindGroup(ctx context.Context, by audit.Actor, roleID, groupID string) error {
	if err := checkActor(by); err != nil {
		return err
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		role, err := getRole(ctx, tx, roleID)
		if err != nil {
			return err
		}
		if err := s.mayManage(ctx, tx, by, role); err != nil {
			return err
		}
		if _, err := groupKind(ctx, tx, groupID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM role_group_assignments WHERE role_id = ? AND group_id = ?`, roleID, groupID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		if err := s.record(ctx, tx, by, ActionGroupUnbind, roleTarget(roleID), map[string]string{"group": groupID}); err != nil {
			return err
		}
		return s.changed(ctx, tx, by)
	})
	if err != nil {
		return fmt.Errorf("roles: unbind group: %w", err)
	}
	return nil
}

// MayAssignTx is MayAssign in tx, for the guards of package rolereach,
// which check in the writing transaction that nobody gains a role through
// the change that by could not assign.
func (s *Service) MayAssignTx(ctx context.Context, tx *sql.Tx, by audit.Actor, roleIDs []string) error {
	if err := checkActor(by); err != nil {
		return err
	}
	if len(roleIDs) == 0 {
		return nil
	}
	g, err := s.grantsOf(ctx, tx, by)
	if err != nil {
		return fmt.Errorf("roles: may assign: %w", err)
	}
	for _, id := range roleIDs {
		role, err := getRole(ctx, tx, id)
		if err != nil {
			return fmt.Errorf("roles: may assign: %w", err)
		}
		if !g.mayManage(role) {
			return access.ErrForbidden
		}
	}
	return nil
}

func scanStrings(rows *sql.Rows) ([]string, error) {
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
