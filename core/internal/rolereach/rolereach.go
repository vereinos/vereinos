// Package rolereach keeps anyone from gaining a role through the data of
// the club (docs/konzept-vereinsstruktur.md, sections 6 and 7, part 3): a
// role bound to a group (roles.Service.BindGroup) comes to every eligible
// account whose member is in the group, so writing a membership, a group,
// the structure, a leaving date or binding an account to a member can hand
// out roles. Each of these ways checks here, in the writing transaction,
// that the actor may assign every role the change newly brings (the
// escalation rules of role.assign, roles.Service.MayAssignTx); otherwise
// the change fails with the bare access.ErrForbidden and rolls back. Any
// other error rolls back as well: in doubt, refused.
//
// A role counts as reached when the member is in one of its groups on any
// day from today on, not only today: a membership that starts next month
// is checked when it is written. The days that matter are today, every
// later start of a membership and every day after an end; none on or after
// the leaving date, the first day without group roles (decision of
// 2026-11-19). Reached roles are computed from the database of the
// transaction, with the state before the change put in where the guard
// knows it (memberships, the rule of a group, an entry of a manual group,
// the leaving date). Where it does not (moving or deleting a department,
// deleting a fee type), the check is conservative: the actor must be
// allowed to assign every role bound to a rule group whose rule names a
// department on the old or new path to the top.
//
// Roles with a scope (part 4-i) cover a department with all its
// sub-departments, so moving a department below one widens the scope: the
// actor must be allowed to assign every role assigned with a scope above
// the new place (StructureGuard).
//
// The package logs nothing; errors name no member, group or person.
package rolereach

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/groups"
	"github.com/vereinos/vereinos/core/internal/roles"
)

// Checker runs the checks against the roles of r.
type Checker struct {
	roles *roles.Service
	now   func() time.Time
}

// New returns a checker with the escalation rules of r.
func New(r *roles.Service) (*Checker, error) {
	if r == nil {
		return nil, errors.New("rolereach: roles are required")
	}
	return &Checker{roles: r, now: time.Now}, nil
}

// today is the current date in the server's time zone, as members.Status.
func (c *Checker) today() string { return c.now().Format(time.DateOnly) }

// user is the actor behind the id a guard of departments or groups gets.
// Those services act for users; a system or module id has no account and
// so no right, which refuses any newly reached role.
func user(id string) audit.Actor { return audit.Actor{Type: audit.ActorUser, ID: id} }

// MembershipGuard compares the roles the member's account reaches before
// and after a write of memberships (departments.SetMembershipGuard): ways
// 1 and 4 (memberships, fee changes, new members with a department,
// imports).
func (c *Checker) MembershipGuard() departments.MembershipGuard {
	return func(ctx context.Context, tx *sql.Tx, by, memberID string, before, _ []departments.Membership) error {
		active, err := activeAccount(ctx, tx, memberID)
		if err != nil || !active {
			return err
		}
		return c.newlyReached(ctx, tx, user(by), memberID, state{memberships: before, hasMemberships: true})
	}
}

// StructureGuard checks moving and deleting a department and deleting a
// fee type (departments.SetStructureGuard), way 2. The state before is
// gone after the write, so it asks for every role bound to a rule group
// whose rule names a department on the path to the top before or after.
func (c *Checker) StructureGuard() departments.StructureGuard {
	return func(ctx context.Context, tx *sql.Tx, by string, ch departments.StructureChange) error {
		var starts []string
		switch ch.Kind {
		case departments.StructureMove:
			starts = []string{ch.DepartmentID, ch.OldParentID}
		case departments.StructureDelete:
			starts = []string{ch.OldParentID}
		case departments.StructureFeeTypeDelete:
			starts = []string{ch.DepartmentID}
		default:
			return fmt.Errorf("rolereach: unknown structure change %q", ch.Kind)
		}
		path := map[string]bool{}
		if ch.Kind == departments.StructureDelete {
			path[ch.DepartmentID] = true
		}
		for _, d := range starts {
			if d == "" {
				continue
			}
			up, err := departments.Ancestors(ctx, tx, d)
			if err != nil {
				return err
			}
			for _, id := range up {
				path[id] = true
			}
		}
		rules, err := groups.Rules(ctx, tx)
		if err != nil {
			return err
		}
		bound, err := bindings(ctx, tx)
		if err != nil {
			return err
		}
		need := map[string]bool{}
		if ch.Kind == departments.StructureMove {
			// Part 4-i: the department and its sub-departments join the scope
			// of every role assigned with a scope above its new place.
			if err := c.scopedAbove(ctx, tx, ch.DepartmentID, need); err != nil {
				return err
			}
		}
		for group, rule := range rules {
			if slices.ContainsFunc(rule, func(l groups.RuleLine) bool { return path[l.DepartmentID] }) {
				for _, r := range bound[group] {
					need[r] = true
				}
			}
		}
		return c.mayAssign(ctx, tx, user(by), need)
	}
}

// scopedAbove adds to need the roles assigned with a scope for a
// department above id, read in tx after the move. A department with such
// an assignment is never deleted (departments.InUseScopedRoles), so only a
// move widens a scope.
func (c *Checker) scopedAbove(ctx context.Context, tx *sql.Tx, id string, need map[string]bool) error {
	up, err := departments.Ancestors(ctx, tx, id)
	if err != nil {
		return err
	}
	rs, err := c.roles.ScopedRolesOn(ctx, tx, up[1:])
	if err != nil {
		return err
	}
	for _, r := range rs {
		need[r] = true
	}
	return nil
}

// GroupGuard checks every write of a group (groups.SetGroupGuard), way 5:
// adding a member to a manual group and changing the rule of a rule group
// compare before and after for each account concerned; deleting a group
// needs the right to manage every role bound to it. Creating a group,
// renaming it and removing a member bring no role.
func (c *Checker) GroupGuard() groups.Guard {
	return func(ctx context.Context, tx *sql.Tx, by string, ch groups.GroupChange) error {
		actor := user(by)
		switch ch.Action {
		case groups.ActionDelete:
			return c.mayAssign(ctx, tx, actor, setOf(ch.RoleIDs))
		case groups.ActionMemberAdd:
			for _, m := range ch.Members {
				active, err := activeAccount(ctx, tx, m)
				if err != nil {
					return err
				}
				if !active {
					continue
				}
				if err := c.newlyReached(ctx, tx, actor, m, state{manualOut: ch.GroupID}); err != nil {
					return err
				}
			}
			return nil
		case groups.ActionUpdate:
			if ch.Kind != groups.KindRule || slices.Equal(ch.RuleBefore, ch.RuleAfter) {
				return nil
			}
			return c.ruleChanged(ctx, tx, actor, ch)
		}
		return nil
	}
}

// ruleChanged checks the accounts a changed rule reaches that the old rule
// did not.
func (c *Checker) ruleChanged(ctx context.Context, tx *sql.Tx, by audit.Actor, ch groups.GroupChange) error {
	bound, err := bindings(ctx, tx)
	if err != nil {
		return err
	}
	if len(bound[ch.GroupID]) == 0 {
		return nil
	}
	if err := c.mayAssign(ctx, tx, by, setOf(bound[ch.GroupID])); !errors.Is(err, access.ErrForbidden) {
		return err
	}
	today := c.today()
	after, err := groups.MembersReachedByRule(ctx, tx, ch.RuleAfter, today)
	if err != nil {
		return err
	}
	before, err := groups.MembersReachedByRule(ctx, tx, ch.RuleBefore, today)
	if err != nil {
		return err
	}
	for _, m := range after {
		if slices.Contains(before, m) {
			continue
		}
		active, err := activeAccount(ctx, tx, m)
		if err != nil {
			return err
		}
		if !active {
			continue
		}
		if err := c.newlyReached(ctx, tx, by, m, state{rules: map[string][]groups.RuleLine{ch.GroupID: ch.RuleBefore}}); err != nil {
			return err
		}
	}
	return nil
}

// CheckMember checks that by may assign every role the member memberID
// reaches through groups (way 6): before an invitation is created or
// redeemed, an account is unlocked or bound to the member. by without an
// id (an invitation whose inviting account is gone) may assign none. It
// fits auth.Service.SetGroupRoleCheck.
func (c *Checker) CheckMember(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID string) error {
	reached, err := c.reached(ctx, tx, memberID, state{})
	if err != nil {
		return err
	}
	return c.mayAssign(ctx, tx, by, reached)
}

// CheckLeave checks, in the writing transaction tx, the leaving date of
// the member memberID that by has just changed (way 3); oldLeftOn is the
// date before ("" for none). It fits members.Service.SetLeaveCheckTx.
// Roles through groups end on the leaving day without a further check, so
// unless by is the system or the account itself, by must be allowed to
// manage every role through groups the account reaches before or after
// the change. Roles that only the change brings (taking back a leaving, a
// later date) need the right to assign them, whoever acts. Both read the
// memberships and groups of tx, so a write that commits before is seen
// and one after checks against the new date. A member without an active
// account passes; unlocking checks later.
func (c *Checker) CheckLeave(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID, oldLeftOn string) error {
	account, err := activeAccountID(ctx, tx, memberID)
	if err != nil || account == "" {
		return wrapLeave(err)
	}
	after, err := c.reached(ctx, tx, memberID, state{})
	if err != nil {
		return wrapLeave(err)
	}
	before, err := c.reached(ctx, tx, memberID, state{leftOn: &oldLeftOn})
	if err != nil {
		return wrapLeave(err)
	}
	self := by.Type == audit.ActorSystem || (by.Type == audit.ActorUser && by.ID == account)
	if !self {
		all := maps.Clone(before)
		maps.Copy(all, after)
		if err := c.mayAssign(ctx, tx, by, all); err != nil {
			return wrapLeave(err)
		}
	}
	return wrapLeave(c.mayAssign(ctx, tx, by, minus(after, before)))
}

func wrapLeave(err error) error {
	if err != nil {
		return fmt.Errorf("rolereach: leave: %w", err)
	}
	return nil
}

// newlyReached fails with access.ErrForbidden if the member's account
// reaches a role after the change (the database of tx) that it did not
// reach before (the database with before put in) and by may not assign
// it.
func (c *Checker) newlyReached(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID string, before state) error {
	after, err := c.reached(ctx, tx, memberID, state{})
	if err != nil || len(after) == 0 {
		return err
	}
	// Who may assign every role reached needs no comparison.
	if err := c.mayAssign(ctx, tx, by, after); !errors.Is(err, access.ErrForbidden) {
		return err
	}
	was, err := c.reached(ctx, tx, memberID, before)
	if err != nil {
		return err
	}
	return c.mayAssign(ctx, tx, by, minus(after, was))
}

// mayAssign fails with the bare access.ErrForbidden unless by may assign
// every role of need.
func (c *Checker) mayAssign(ctx context.Context, tx *sql.Tx, by audit.Actor, need map[string]bool) error {
	if len(need) == 0 {
		return nil
	}
	if by.ID == "" {
		return access.ErrForbidden
	}
	err := c.roles.MayAssignTx(ctx, tx, by, slices.Sorted(maps.Keys(need)))
	switch {
	case err == nil:
		return nil
	case errors.Is(err, access.ErrForbidden), errors.Is(err, roles.ErrNotFound):
		return access.ErrForbidden
	}
	return err
}

// state is what reached puts in instead of the database: the state of a
// member before a change.
type state struct {
	// memberships replaces the memberships of the member if
	// hasMemberships.
	memberships    []departments.Membership
	hasMemberships bool
	// leftOn, if not nil, replaces the leaving date ("" for none).
	leftOn *string
	// manualOut is a manual group the member is taken out of.
	manualOut string
	// rules replace the rules of the groups named.
	rules map[string][]groups.RuleLine
}

// reached returns the roles bound to a group the member memberID is in
// on any day from today on, read in tx with st put in. A member that does
// not exist reaches none.
func (c *Checker) reached(ctx context.Context, tx *sql.Tx, memberID string, st state) (map[string]bool, error) {
	out := map[string]bool{}
	bound, err := bindings(ctx, tx)
	if err != nil || len(bound) == 0 {
		return out, err
	}
	var left sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT left_on FROM members WHERE id = ?`, memberID).Scan(&left)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	leftOn := left.String
	if st.leftOn != nil {
		leftOn = *st.leftOn
	}
	ms := st.memberships
	if !st.hasMemberships {
		if ms, err = departments.MembershipsIn(ctx, tx, memberID); err != nil {
			return nil, err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT group_id FROM group_members WHERE member_id = ?`, memberID)
	if err != nil {
		return nil, err
	}
	manual := map[string]bool{}
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			rows.Close()
			return nil, err
		}
		manual[g] = g != st.manualOut
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rules, err := groups.Rules(ctx, tx)
	if err != nil {
		return nil, err
	}
	for g, r := range st.rules {
		rules[g] = r
	}
	within := map[string][]string{}
	for _, m := range ms {
		if within[m.DepartmentID] == nil {
			if within[m.DepartmentID], err = departments.Ancestors(ctx, tx, m.DepartmentID); err != nil {
				return nil, err
			}
		}
	}
	for _, day := range days(c.today(), leftOn, ms) {
		var places []departments.Placement
		for _, m := range ms {
			if m.StartedOn <= day && (m.EndedOn == "" || day <= m.EndedOn) {
				places = append(places, departments.Placement{DepartmentID: m.DepartmentID, FeeTypeID: m.FeeTypeID})
			}
		}
		for g, rs := range bound {
			if manual[g] || groups.RuleMatches(rules[g], places, within) {
				for _, r := range rs {
					out[r] = true
				}
			}
		}
	}
	return out, nil
}

// days returns the days on which the groups of a member can change from
// today on: today, every later start of a membership and every day after
// an end, before the leaving date leftOn ("" for none).
func days(today, leftOn string, ms []departments.Membership) []string {
	set := map[string]bool{today: true}
	for _, m := range ms {
		if m.StartedOn > today {
			set[m.StartedOn] = true
		}
		if m.EndedOn != "" {
			if t, err := time.Parse(time.DateOnly, m.EndedOn); err == nil {
				if next := t.AddDate(0, 0, 1).Format(time.DateOnly); next > today {
					set[next] = true
				}
			}
		}
	}
	out := slices.Sorted(maps.Keys(set))
	return slices.DeleteFunc(out, func(d string) bool { return leftOn != "" && d >= leftOn })
}

// bindings returns per group the roles bound to it.
func bindings(ctx context.Context, q departments.Querier) (map[string][]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT group_id, role_id FROM role_group_assignments ORDER BY group_id, role_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var g, r string
		if err := rows.Scan(&g, &r); err != nil {
			return nil, err
		}
		out[g] = append(out[g], r)
	}
	return out, rows.Err()
}

// activeAccountID returns the account of the member that holds group
// roles while the member is in a group: regular, not locked, member not
// erased; "" if there is none.
func activeAccountID(ctx context.Context, q departments.Querier, memberID string) (string, error) {
	var id string
	err := q.QueryRowContext(ctx, `SELECT id FROM accounts
		WHERE member_id = ? AND kind = 'regular' AND disabled_at IS NULL AND member_erased_at IS NULL`, memberID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func activeAccount(ctx context.Context, q departments.Querier, memberID string) (bool, error) {
	id, err := activeAccountID(ctx, q, memberID)
	return id != "", err
}

func setOf(ids []string) map[string]bool {
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}

// minus returns the keys of a that b lacks.
func minus(a, b map[string]bool) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		if !b[k] {
			out[k] = true
		}
	}
	return out
}
