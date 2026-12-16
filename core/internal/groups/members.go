package groups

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

	"github.com/vereinos/vereinos/core/internal/departments"
)

// activeOn is the condition "member m is active on the day ?2", as
// members.Status: the leaving day is the first day out.
const activeOn = `(m.left_on IS NULL OR m.left_on > ?2)`

// MembersOf returns the members of the group groupID on day (YYYY-MM-DD),
// sorted, once each: for a manual group its entries of members active on
// day, for a rule group the members one of its lines matches. q is
// *sql.DB or *sql.Tx; ErrNotFound if there is no group groupID.
func MembersOf(ctx context.Context, q departments.Querier, groupID, day string) ([]string, error) {
	g, err := groupIn(ctx, q, groupID)
	if err != nil {
		return nil, fmt.Errorf("groups: members of %s: %w", groupID, err)
	}
	ids, err := membersOf(ctx, q, g, day)
	if err != nil {
		return nil, fmt.Errorf("groups: members of %s: %w", groupID, err)
	}
	return ids, nil
}

func membersOf(ctx context.Context, q departments.Querier, g Group, day string) ([]string, error) {
	return membersBy(ctx, q, g, day, departments.MembersIn)
}

// MembersReached returns the members of the group groupID on any day from
// day (YYYY-MM-DD) on, sorted, once each: those it has today or will have
// by a membership that starts later, as far as they have not left by then.
// Part 3 counts them as the reach of a role bound to the group. q is
// *sql.DB or *sql.Tx; ErrNotFound if there is no group groupID.
func MembersReached(ctx context.Context, q departments.Querier, groupID, day string) ([]string, error) {
	g, err := groupIn(ctx, q, groupID)
	if err != nil {
		return nil, fmt.Errorf("groups: members reached by %s: %w", groupID, err)
	}
	ids, err := membersBy(ctx, q, g, day, departments.MembersFrom)
	if err != nil {
		return nil, fmt.Errorf("groups: members reached by %s: %w", groupID, err)
	}
	return ids, nil
}

// MembersReachedByRule is MembersReached for a rule group with rule, as
// it is or as it was before a change.
func MembersReachedByRule(ctx context.Context, q departments.Querier, rule []RuleLine, day string) ([]string, error) {
	ids, err := membersBy(ctx, q, Group{Kind: KindRule, Rule: rule}, day, departments.MembersFrom)
	if err != nil {
		return nil, fmt.Errorf("groups: members reached by rule: %w", err)
	}
	return ids, nil
}

// membersBy returns the members of g: for a manual group its entries of
// members active on day (and so on every day before they leave), for a
// rule group the members in finds for one of its lines.
func membersBy(ctx context.Context, q departments.Querier, g Group, day string,
	in func(ctx context.Context, q departments.Querier, deptIDs, feeTypeIDs []string, day string) ([]string, error)) ([]string, error) {
	if g.Kind == KindManual {
		rows, err := q.QueryContext(ctx, `SELECT gm.member_id FROM group_members gm JOIN members m ON m.id = gm.member_id
			WHERE gm.group_id = ?1 AND `+activeOn+` ORDER BY gm.member_id`, g.ID, day)
		if err != nil {
			return nil, err
		}
		return scanIDs(rows)
	}
	// Lines without a fee type need one query for all their departments,
	// each line with a fee type one of its own.
	set := map[string]bool{}
	var plain []string
	for _, l := range g.Rule {
		depts := []string{l.DepartmentID}
		if l.Subtree {
			var err error
			if depts, err = departments.Subtree(ctx, q, l.DepartmentID); err != nil {
				return nil, err
			}
		}
		if l.FeeTypeID == "" {
			plain = append(plain, depts...)
			continue
		}
		ids, err := in(ctx, q, depts, []string{l.FeeTypeID}, day)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			set[id] = true
		}
	}
	if len(plain) > 0 {
		ids, err := in(ctx, q, plain, nil, day)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			set[id] = true
		}
	}
	return slices.Sorted(maps.Keys(set)), nil
}

// Rules returns the rule lines of every rule group in their order, read
// in q (*sql.DB or *sql.Tx).
func Rules(ctx context.Context, q departments.Querier) (map[string][]RuleLine, error) {
	rules, err := loadRules(ctx, q, "")
	if err != nil {
		return nil, fmt.Errorf("groups: rules: %w", err)
	}
	return rules, nil
}

// RuleMatches reports whether one line of rule matches one of the
// placements of a member on a day; within[d] are d and the departments
// above it (departments.Ancestors) for each department of places.
func RuleMatches(rule []RuleLine, places []departments.Placement, within map[string][]string) bool {
	return slices.ContainsFunc(rule, func(l RuleLine) bool { return matches(l, places, within) })
}

// GroupsOfMember returns the groups the member memberID is in on day
// (YYYY-MM-DD), sorted, once each. q is *sql.DB or *sql.Tx; a member that
// does not exist is in none.
func GroupsOfMember(ctx context.Context, q departments.Querier, memberID, day string) ([]string, error) {
	ids, err := groupsOfMember(ctx, q, memberID, day)
	if err != nil {
		return nil, fmt.Errorf("groups: groups of %s: %w", memberID, err)
	}
	return ids, nil
}

func groupsOfMember(ctx context.Context, q departments.Querier, memberID, day string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT gm.group_id FROM group_members gm JOIN members m ON m.id = gm.member_id
		WHERE gm.member_id = ?1 AND `+activeOn, memberID, day)
	if err != nil {
		return nil, err
	}
	manual, err := scanIDs(rows)
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, id := range manual {
		set[id] = true
	}
	places, err := departments.PlacementsOf(ctx, q, memberID, day)
	if err != nil {
		return nil, err
	}
	if len(places) > 0 {
		// within[d] are d and the departments above it, so a line with
		// subtree matches when its department is among them.
		within := map[string][]string{}
		for _, p := range places {
			if within[p.DepartmentID] == nil {
				if within[p.DepartmentID], err = departments.Ancestors(ctx, q, p.DepartmentID); err != nil {
					return nil, err
				}
			}
		}
		rules, err := loadRules(ctx, q, "")
		if err != nil {
			return nil, err
		}
		for id, rule := range rules {
			if RuleMatches(rule, places, within) {
				set[id] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(set)), nil
}

// matches reports whether line l matches one of the placements of a
// member.
func matches(l RuleLine, places []departments.Placement, within map[string][]string) bool {
	for _, p := range places {
		inDept := p.DepartmentID == l.DepartmentID || l.Subtree && slices.Contains(within[p.DepartmentID], l.DepartmentID)
		if inDept && (l.FeeTypeID == "" || l.FeeTypeID == p.FeeTypeID) {
			return true
		}
	}
	return false
}

// Counts returns per group how many members it has on day.
func (s *Service) Counts(ctx context.Context, gs []Group, day string) (map[string]int, error) {
	out := make(map[string]int, len(gs))
	for _, g := range gs {
		ids, err := membersOf(ctx, s.st.DB(), g, day)
		if err != nil {
			return nil, fmt.Errorf("groups: count %s: %w", g.ID, err)
		}
		out[g.ID] = len(ids)
	}
	return out, nil
}

// Member is a member of a group on a day with its name; Source is the
// kind of the group, AddedAt (RFC 3339) when the member was put into a
// manual group, "" in a rule group.
type Member struct {
	ID         string
	GivenName  string
	FamilyName string
	Source     Kind
	AddedAt    string
}

// Members returns the members of the group groupID on day with their
// names, sorted by family and given name.
func (s *Service) Members(ctx context.Context, groupID, day string) ([]Member, error) {
	db := s.st.DB()
	g, err := groupIn(ctx, db, groupID)
	if err != nil {
		return nil, fmt.Errorf("groups: members of %s: %w", groupID, err)
	}
	ids, err := membersOf(ctx, db, g, day)
	if err != nil {
		return nil, fmt.Errorf("groups: members of %s: %w", groupID, err)
	}
	list, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT m.id, m.given_name, m.family_name, coalesce(gm.added_at, '') FROM members m
		LEFT JOIN group_members gm ON gm.member_id = m.id AND gm.group_id = ?1
		WHERE m.id IN (SELECT value FROM json_each(?2))`, g.ID, string(list))
	if err != nil {
		return nil, fmt.Errorf("groups: members of %s: %w", groupID, err)
	}
	defer rows.Close()
	out := make([]Member, 0, len(ids))
	for rows.Next() {
		m := Member{Source: g.Kind}
		if err := rows.Scan(&m.ID, &m.GivenName, &m.FamilyName, &m.AddedAt); err != nil {
			return nil, fmt.Errorf("groups: members of %s: %w", groupID, err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("groups: members of %s: %w", groupID, err)
	}
	slices.SortFunc(out, func(a, b Member) int {
		return cmp.Or(
			strings.Compare(strings.ToLower(a.FamilyName), strings.ToLower(b.FamilyName)),
			strings.Compare(strings.ToLower(a.GivenName), strings.ToLower(b.GivenName)),
			strings.Compare(a.ID, b.ID))
	})
	return out, nil
}

// GroupNamesOf returns per member of memberIDs the names of the groups
// it is in on day, in the order of List; members in none are left out.
// It reads the groups, the manual entries and the placements once for all
// of memberIDs and matches the rules in memory, so an export page costs a
// few queries, not some per member.
func (s *Service) GroupNamesOf(ctx context.Context, memberIDs []string, day string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(memberIDs) == 0 {
		return out, nil
	}
	db := s.st.DB()
	all, err := loadGroups(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("groups: group names: %w", err)
	}
	list, err := json.Marshal(memberIDs)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT gm.member_id, gm.group_id FROM group_members gm JOIN members m ON m.id = gm.member_id
		WHERE gm.member_id IN (SELECT value FROM json_each(?1)) AND `+activeOn, string(list), day)
	if err != nil {
		return nil, fmt.Errorf("groups: group names: %w", err)
	}
	manual := map[string]map[string]bool{}
	for rows.Next() {
		var member, group string
		if err := rows.Scan(&member, &group); err != nil {
			rows.Close()
			return nil, fmt.Errorf("groups: group names: %w", err)
		}
		if manual[member] == nil {
			manual[member] = map[string]bool{}
		}
		manual[member][group] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("groups: group names: %w", err)
	}
	places, err := departments.PlacementsOfMembers(ctx, db, memberIDs, day)
	if err != nil {
		return nil, fmt.Errorf("groups: group names: %w", err)
	}
	// within[d] are d and the departments above it, as in groupsOfMember.
	within := map[string][]string{}
	for _, ps := range places {
		for _, p := range ps {
			if within[p.DepartmentID] == nil {
				if within[p.DepartmentID], err = departments.Ancestors(ctx, db, p.DepartmentID); err != nil {
					return nil, fmt.Errorf("groups: group names: %w", err)
				}
			}
		}
	}
	for _, id := range memberIDs {
		if out[id] != nil {
			continue // id twice in memberIDs
		}
		for _, g := range all {
			in := manual[id][g.ID]
			if g.Kind == KindRule {
				in = slices.ContainsFunc(g.Rule, func(l RuleLine) bool { return matches(l, places[id], within) })
			}
			if in {
				out[id] = append(out[id], g.Name)
			}
		}
	}
	return out, nil
}

// GroupsOf returns the groups the member memberID is in on day, sorted by
// name; ErrMemberNotFound if there is no such member.
func (s *Service) GroupsOf(ctx context.Context, memberID, day string) ([]Group, error) {
	db := s.st.DB()
	if !departments.ValidID(memberID) {
		return nil, ErrMemberNotFound
	}
	var one int
	err := db.QueryRowContext(ctx, `SELECT 1 FROM members WHERE id = ?`, memberID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrMemberNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("groups: groups of %s: %w", memberID, err)
	}
	ids, err := GroupsOfMember(ctx, db, memberID, day)
	if err != nil {
		return nil, err
	}
	all, err := loadGroups(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("groups: groups of %s: %w", memberID, err)
	}
	return slices.DeleteFunc(all, func(g Group) bool { return !slices.Contains(ids, g.ID) }), nil
}

func scanIDs(rows *sql.Rows) ([]string, error) {
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
