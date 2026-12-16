// Package groups keeps groups of members (docs/konzept-vereinsstruktur.md,
// part 2): manual groups whose members are added by hand, and rule groups
// whose members follow from departments and fee types. The members of a
// rule group are computed for a day on every read and never stored, so
// they never go stale (MembersOf, GroupsOfMember).
//
// Every write goes through change, one service function per kind of write
// (Create, Update, Delete, AddMember, RemoveMember). It runs the guard set
// with SetGroupGuard in the writing transaction, after the write and before
// the commit, and records the change in the audit log in the same
// transaction. vos-core sets package rolereach as the guard: nobody gains
// a role bound to a group (part 3) they could not assign.
//
// Names of groups can hint at special categories of personal data (Art. 9
// GDPR, e.g. a rehabilitation sports group) once they are tied to a
// member. They never appear in logs or audit entries; those name ids and
// field names only.
package groups

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Audit log target type and actions.
const (
	TargetGroup = "group"

	ActionCreate       = "group.create"
	ActionUpdate       = "group.update"
	ActionDelete       = "group.delete"
	ActionMemberAdd    = "group.member_add"
	ActionMemberRemove = "group.member_remove"
)

// Limits.
const (
	MaxGroups    = 200
	MaxRuleLines = 20
)

// Kind of a group; it never changes.
type Kind string

const (
	// KindManual: members are added and removed by hand.
	KindManual Kind = "manual"
	// KindRule: members follow from the rule.
	KindRule Kind = "rule"
)

// Field error codes beyond those of package departments.
const (
	// CodeFixed: the kind of a group cannot change.
	CodeFixed = "fixed"
	// CodeDuplicate: the rule has the same line twice.
	CodeDuplicate = "duplicate"
	// CodeLeft: the member has left the club.
	CodeLeft = "left"
)

var (
	// ErrNotFound means there is no group with the given id, or the member
	// is not in the manual group.
	ErrNotFound = errors.New("groups: not found")
	// ErrMemberNotFound means there is no member with the given id.
	ErrMemberNotFound = errors.New("groups: member not found")
	// ErrRuleGroup means members of a rule group cannot be added or
	// removed by hand (HTTP 409 rule_group).
	ErrRuleGroup = errors.New("groups: members of a rule group follow from its rule")
)

// ValidationError lists the invalid fields with a code each (the codes of
// package departments and those above). It never carries the rejected
// values.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("groups: invalid input in %d field(s)", len(e.Fields))
}

// ConflictError means a name or key is taken (HTTP 409 exists).
type ConflictError struct {
	Fields map[string]string
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("groups: %d field(s) taken", len(e.Fields))
}

// RuleLine is one line of a rule: the members with a membership effective
// on the day in the department (with Subtree also in its sub-departments)
// and, unless FeeTypeID is "", with that fee type. A line with a fee type
// has no Subtree.
type RuleLine struct {
	DepartmentID string
	Subtree      bool
	FeeTypeID    string
}

// Group is a group of the club. Rule is nil for a manual group.
type Group struct {
	ID        string
	Key       string
	Name      string
	Kind      Kind
	Rule      []RuleLine
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewGroup holds the fields for Create. Key "" lets the service suggest
// one from the name; Rule is for a rule group only.
type NewGroup struct {
	Name string
	Key  string
	Kind Kind
	Rule []RuleLine
}

// Changes holds the fields for Update; nil leaves a field as it is. Kind
// may only repeat the kind of the group; Rule is for a rule group only.
type Changes struct {
	Name *string
	Key  *string
	Kind *Kind
	Rule *[]RuleLine
}

// GroupChange is what the guard gets: the action (one of the Action
// constants), the group with its kind, its rule before and after the
// change (nil where there is none) and the members concerned: the member
// added or removed, and for a deleted manual group every member it had.
// For the rule of a rule group the guard derives the members itself
// (MembersOf in tx). RoleIDs are the roles bound to a deleted group
// (part 3); the bindings are gone with the group when the guard runs.
type GroupChange struct {
	Action     string
	GroupID    string
	Kind       Kind
	RuleBefore []RuleLine
	RuleAfter  []RuleLine
	Members    []string
	RoleIDs    []string
}

// Guard runs in every transaction that writes a group, after the write and
// before the commit, with by (the id of the actor). An error rolls back
// everything.
type Guard func(ctx context.Context, tx *sql.Tx, by string, change GroupChange) error

// Service works on the group tables of the core store.
type Service struct {
	st    *store.Store
	log   *audit.Log
	now   func() time.Time
	guard Guard
}

// New returns a service that records every change in log.
func New(st *store.Store, log *audit.Log) (*Service, error) {
	if st == nil {
		return nil, errors.New("groups: store is nil")
	}
	if log == nil {
		return nil, errors.New("groups: audit log is nil")
	}
	return &Service{st: st, log: log, now: time.Now}, nil
}

// SetGroupGuard sets the guard of every write. Call it before the service
// is used.
func (s *Service) SetGroupGuard(g Guard) { s.guard = g }

// Today is the current date in the server's time zone, as members.Status.
func (s *Service) Today() string { return s.now().Format(time.DateOnly) }

func (s *Service) timestamp() string { return s.now().UTC().Format(time.RFC3339) }

// loadGroups returns every group with its rule, sorted by name.
func loadGroups(ctx context.Context, q departments.Querier) ([]Group, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, key, name, kind, created_at, updated_at FROM groups`)
	if err != nil {
		return nil, err
	}
	var out []Group
	byID := map[string]int{}
	for rows.Next() {
		var g Group
		var created, updated string
		if err := rows.Scan(&g.ID, &g.Key, &g.Name, &g.Kind, &created, &updated); err != nil {
			rows.Close()
			return nil, err
		}
		g.CreatedAt, _ = time.Parse(time.RFC3339, created)
		g.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
		byID[g.ID] = len(out)
		out = append(out, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rules, err := loadRules(ctx, q, "")
	if err != nil {
		return nil, err
	}
	for id, rule := range rules {
		if i, ok := byID[id]; ok {
			out[i].Rule = rule
		}
	}
	for i := range out {
		if out[i].Kind == KindRule && out[i].Rule == nil {
			out[i].Rule = []RuleLine{}
		}
	}
	slices.SortFunc(out, func(a, b Group) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out, nil
}

// loadRules returns the rule lines per group in their order, of the group
// groupID only unless that is "".
func loadRules(ctx context.Context, q departments.Querier, groupID string) (map[string][]RuleLine, error) {
	query := `SELECT group_id, department_id, subtree, coalesce(fee_type_id, '') FROM group_rules`
	var args []any
	if groupID != "" {
		query += ` WHERE group_id = ?`
		args = append(args, groupID)
	}
	rows, err := q.QueryContext(ctx, query+` ORDER BY group_id, position`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]RuleLine{}
	for rows.Next() {
		var id string
		var l RuleLine
		if err := rows.Scan(&id, &l.DepartmentID, &l.Subtree, &l.FeeTypeID); err != nil {
			return nil, err
		}
		out[id] = append(out[id], l)
	}
	return out, rows.Err()
}

// groupIn reads the group id with its rule; ErrNotFound if there is none.
func groupIn(ctx context.Context, q departments.Querier, id string) (Group, error) {
	if !departments.ValidID(id) {
		return Group{}, ErrNotFound
	}
	var g Group
	var created, updated string
	err := q.QueryRowContext(ctx, `SELECT id, key, name, kind, created_at, updated_at FROM groups WHERE id = ?`, id).
		Scan(&g.ID, &g.Key, &g.Name, &g.Kind, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return Group{}, ErrNotFound
	}
	if err != nil {
		return Group{}, err
	}
	g.CreatedAt, _ = time.Parse(time.RFC3339, created)
	g.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
	if g.Kind == KindRule {
		rules, err := loadRules(ctx, q, id)
		if err != nil {
			return Group{}, err
		}
		g.Rule = rules[id]
		if g.Rule == nil {
			g.Rule = []RuleLine{}
		}
	}
	return g, nil
}

// RoleIDsOf returns the ids of the roles bound to the group groupID
// (table role_group_assignments of package roles, migration 0044),
// sorted. It names no person. q is *sql.DB or *sql.Tx.
func RoleIDsOf(ctx context.Context, q departments.Querier, groupID string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT role_id FROM role_group_assignments WHERE group_id = ? ORDER BY role_id`, groupID)
	if err != nil {
		return nil, fmt.Errorf("groups: roles of %s: %w", groupID, err)
	}
	ids, err := scanIDs(rows)
	if err != nil {
		return nil, fmt.Errorf("groups: roles of %s: %w", groupID, err)
	}
	return ids, nil
}

// List returns all groups with their rules, sorted by name.
func (s *Service) List(ctx context.Context) ([]Group, error) {
	return ListIn(ctx, s.st.DB())
}

// ListIn is List read in q (*sql.DB or *sql.Tx).
func ListIn(ctx context.Context, q departments.Querier) ([]Group, error) {
	gs, err := loadGroups(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("groups: list: %w", err)
	}
	return gs, nil
}

// Get returns the group id; ErrNotFound if there is none.
func (s *Service) Get(ctx context.Context, id string) (Group, error) {
	g, err := groupIn(ctx, s.st.DB(), id)
	if err != nil {
		return Group{}, fmt.Errorf("groups: get %s: %w", id, err)
	}
	return g, nil
}

// change is the one way to write groups. fn runs in a transaction with all
// groups as they are there; it writes and records and returns the change
// for the guard, nil when it wrote nothing.
func (s *Service) change(ctx context.Context, by audit.Actor, fn func(tx *sql.Tx, all []Group) (*GroupChange, error)) error {
	return s.changeIn(ctx, nil, by, fn)
}

// changeIn is change in the caller's transaction tx, or in a transaction
// of its own if tx is nil.
func (s *Service) changeIn(ctx context.Context, tx *sql.Tx, by audit.Actor, fn func(tx *sql.Tx, all []Group) (*GroupChange, error)) error {
	if err := checkActor(by); err != nil {
		return err
	}
	if tx == nil {
		return s.st.Tx(ctx, func(tx *sql.Tx) error { return s.writeIn(ctx, tx, by, fn) })
	}
	return s.writeIn(ctx, tx, by, fn)
}

func (s *Service) writeIn(ctx context.Context, tx *sql.Tx, by audit.Actor, fn func(tx *sql.Tx, all []Group) (*GroupChange, error)) error {
	all, err := loadGroups(ctx, tx)
	if err != nil {
		return err
	}
	c, err := fn(tx, all)
	if err != nil {
		return err
	}
	if c != nil && s.guard != nil {
		if err := s.guard(ctx, tx, by.ID, *c); err != nil {
			return fmt.Errorf("group guard: %w", err)
		}
	}
	return nil
}

// conflicts returns the fields of name and key that another group than
// self already uses; the name is compared without case.
func conflicts(all []Group, self, name, key string) map[string]string {
	out := map[string]string{}
	for _, o := range all {
		if o.ID == self {
			continue
		}
		if strings.EqualFold(o.Name, name) {
			out["name"] = departments.CodeExists
		}
		if key != "" && o.Key == key {
			out["key"] = departments.CodeExists
		}
	}
	return out
}

// Create validates ng and stores a new group.
func (s *Service) Create(ctx context.Context, by audit.Actor, ng NewGroup) (Group, error) {
	return s.create(ctx, nil, by, ng, "")
}

// CreateTx is Create in the caller's write transaction tx; a non-empty
// source goes into the details of the audit entry ("transport"). The
// guard runs in tx as well.
func (s *Service) CreateTx(ctx context.Context, tx *sql.Tx, by audit.Actor, ng NewGroup, source string) (Group, error) {
	return s.create(ctx, tx, by, ng, source)
}

func (s *Service) create(ctx context.Context, tx *sql.Tx, by audit.Actor, ng NewGroup, source string) (Group, error) {
	fields := map[string]string{}
	name := departments.CheckName(fields, "name", ng.Name)
	key := strings.TrimSpace(ng.Key)
	if key != "" {
		departments.CheckKey(fields, "key", key)
	}
	switch ng.Kind {
	case KindManual:
		if len(ng.Rule) > 0 {
			fields["rule"] = departments.CodeInvalid
		}
	case KindRule:
		checkRuleShape(fields, ng.Rule)
	case "":
		fields["kind"] = departments.CodeRequired
	default:
		fields["kind"] = departments.CodeInvalid
	}
	if len(fields) > 0 {
		return Group{}, &ValidationError{Fields: fields}
	}
	ts := s.timestamp()
	g := Group{ID: departments.NewID(), Name: name, Kind: ng.Kind}
	if g.Kind == KindRule {
		g.Rule = slices.Clone(ng.Rule)
	}
	g.CreatedAt, _ = time.Parse(time.RFC3339, ts)
	g.UpdatedAt = g.CreatedAt
	err := s.changeIn(ctx, tx, by, func(tx *sql.Tx, all []Group) (*GroupChange, error) {
		if len(all) >= MaxGroups {
			return nil, &ValidationError{Fields: map[string]string{"groups": departments.CodeTooMany}}
		}
		if g.Kind == KindRule {
			if err := checkRule(ctx, tx, g.Rule); err != nil {
				return nil, err
			}
		}
		conflict := conflicts(all, "", name, key)
		if key == "" {
			key = departments.UniqueKey(departments.SuggestKeyOr(name, "group"), func(k string) bool {
				return slices.ContainsFunc(all, func(o Group) bool { return o.Key == k })
			})
		}
		if len(conflict) > 0 {
			return nil, &ConflictError{Fields: conflict}
		}
		g.Key = key
		if _, err := tx.ExecContext(ctx, `INSERT INTO groups (id, key, name, kind, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			g.ID, g.Key, g.Name, g.Kind, ts, ts); err != nil {
			return nil, err
		}
		if err := writeRule(ctx, tx, g.ID, g.Rule); err != nil {
			return nil, err
		}
		changed := "key,kind,name"
		if g.Kind == KindRule {
			changed += ",rule"
		}
		if err := s.record(ctx, tx, by, ActionCreate, g.ID, withSource(map[string]string{"fields": changed}, source)); err != nil {
			return nil, err
		}
		return &GroupChange{Action: ActionCreate, GroupID: g.ID, Kind: g.Kind, RuleAfter: g.Rule}, nil
	})
	if err != nil {
		return Group{}, fmt.Errorf("groups: create: %w", err)
	}
	return g, nil
}

// Update renames a group, changes its key or the rule of a rule group. The
// kind stays. If nothing changes, it writes and records nothing.
func (s *Service) Update(ctx context.Context, by audit.Actor, id string, c Changes) (Group, error) {
	return s.update(ctx, nil, by, id, c, "")
}

// UpdateTx is Update in the caller's write transaction tx, with source as
// in CreateTx.
func (s *Service) UpdateTx(ctx context.Context, tx *sql.Tx, by audit.Actor, id string, c Changes, source string) (Group, error) {
	return s.update(ctx, tx, by, id, c, source)
}

func (s *Service) update(ctx context.Context, tx *sql.Tx, by audit.Actor, id string, c Changes, source string) (Group, error) {
	fields := map[string]string{}
	var name, key string
	if c.Name != nil {
		name = departments.CheckName(fields, "name", *c.Name)
	}
	if c.Key != nil {
		key = strings.TrimSpace(*c.Key)
		departments.CheckKey(fields, "key", key)
	}
	if c.Rule != nil {
		checkRuleShape(fields, *c.Rule)
	}
	if len(fields) > 0 {
		return Group{}, &ValidationError{Fields: fields}
	}
	if !departments.ValidID(id) {
		return Group{}, ErrNotFound
	}
	var g Group
	err := s.changeIn(ctx, tx, by, func(tx *sql.Tx, all []Group) (*GroupChange, error) {
		i := slices.IndexFunc(all, func(o Group) bool { return o.ID == id })
		if i < 0 {
			return nil, ErrNotFound
		}
		g = all[i]
		before := g.Rule
		switch {
		case c.Kind != nil && *c.Kind != g.Kind:
			return nil, &ValidationError{Fields: map[string]string{"kind": CodeFixed}}
		case c.Rule != nil && g.Kind != KindRule:
			return nil, &ValidationError{Fields: map[string]string{"rule": departments.CodeInvalid}}
		}
		var changed []string
		if c.Key != nil && key != g.Key {
			g.Key = key
			changed = append(changed, "key")
		}
		if c.Name != nil && name != g.Name {
			g.Name = name
			changed = append(changed, "name")
		}
		ruleChanged := c.Rule != nil && !slices.Equal(*c.Rule, g.Rule)
		if ruleChanged {
			if err := checkRule(ctx, tx, *c.Rule); err != nil {
				return nil, err
			}
			g.Rule = slices.Clone(*c.Rule)
			changed = append(changed, "rule")
		}
		if len(changed) == 0 {
			return nil, nil
		}
		if conflict := conflicts(all, id, g.Name, g.Key); len(conflict) > 0 {
			return nil, &ConflictError{Fields: conflict}
		}
		ts := s.timestamp()
		g.UpdatedAt, _ = time.Parse(time.RFC3339, ts)
		if _, err := tx.ExecContext(ctx, `UPDATE groups SET key = ?, name = ?, updated_at = ? WHERE id = ?`, g.Key, g.Name, ts, id); err != nil {
			return nil, err
		}
		if ruleChanged {
			if _, err := tx.ExecContext(ctx, `DELETE FROM group_rules WHERE group_id = ?`, id); err != nil {
				return nil, err
			}
			if err := writeRule(ctx, tx, id, g.Rule); err != nil {
				return nil, err
			}
		}
		if err := s.record(ctx, tx, by, ActionUpdate, id, withSource(map[string]string{"fields": strings.Join(changed, ",")}, source)); err != nil {
			return nil, err
		}
		return &GroupChange{Action: ActionUpdate, GroupID: id, Kind: g.Kind, RuleBefore: before, RuleAfter: g.Rule}, nil
	})
	if err != nil {
		return Group{}, fmt.Errorf("groups: update %s: %w", id, err)
	}
	return g, nil
}

// Delete removes a group with its rule and its entries.
func (s *Service) Delete(ctx context.Context, by audit.Actor, id string) error {
	if !departments.ValidID(id) {
		return ErrNotFound
	}
	err := s.change(ctx, by, func(tx *sql.Tx, all []Group) (*GroupChange, error) {
		i := slices.IndexFunc(all, func(o Group) bool { return o.ID == id })
		if i < 0 {
			return nil, ErrNotFound
		}
		g := all[i]
		rows, err := tx.QueryContext(ctx, `SELECT member_id FROM group_members WHERE group_id = ? ORDER BY member_id`, id)
		if err != nil {
			return nil, err
		}
		var entries []string
		for rows.Next() {
			var m string
			if err := rows.Scan(&m); err != nil {
				rows.Close()
				return nil, err
			}
			entries = append(entries, m)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		roleIDs, err := RoleIDsOf(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM groups WHERE id = ?`, id); err != nil {
			return nil, err
		}
		// The bindings go by cascade; the entry keeps which they were.
		if err := s.record(ctx, tx, by, ActionDelete, id, roleIDsDetails(roleIDs)); err != nil {
			return nil, err
		}
		return &GroupChange{Action: ActionDelete, GroupID: id, Kind: g.Kind, RuleBefore: g.Rule, Members: entries, RoleIDs: roleIDs}, nil
	})
	if err != nil {
		return fmt.Errorf("groups: delete %s: %w", id, err)
	}
	return nil
}

// AddMember puts the member memberID into the manual group groupID. A
// member already in it stays without a write. A member who has left
// cannot be added (field member_id = left).
func (s *Service) AddMember(ctx context.Context, by audit.Actor, groupID, memberID string) error {
	if !departments.ValidID(groupID) {
		return ErrNotFound
	}
	err := s.change(ctx, by, func(tx *sql.Tx, _ []Group) (*GroupChange, error) {
		g, err := groupIn(ctx, tx, groupID)
		if err != nil {
			return nil, err
		}
		if g.Kind != KindManual {
			return nil, ErrRuleGroup
		}
		if !departments.ValidID(memberID) {
			return nil, &ValidationError{Fields: map[string]string{"member_id": departments.CodeUnknown}}
		}
		var left sql.NullString
		err = tx.QueryRowContext(ctx, `SELECT left_on FROM members WHERE id = ?`, memberID).Scan(&left)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return nil, &ValidationError{Fields: map[string]string{"member_id": departments.CodeUnknown}}
		case err != nil:
			return nil, err
		case left.Valid && left.String <= s.Today():
			return nil, &ValidationError{Fields: map[string]string{"member_id": CodeLeft}}
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO group_members (group_id, member_id, added_at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`,
			groupID, memberID, s.timestamp())
		if err != nil {
			return nil, err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return nil, err
		}
		if err := s.record(ctx, tx, by, ActionMemberAdd, groupID, map[string]string{"member": memberID}); err != nil {
			return nil, err
		}
		return &GroupChange{Action: ActionMemberAdd, GroupID: groupID, Kind: g.Kind, Members: []string{memberID}}, nil
	})
	if err != nil {
		return fmt.Errorf("groups: add member to %s: %w", groupID, err)
	}
	return nil
}

// RemoveMember takes the member memberID out of the manual group groupID;
// the row is deleted at once. ErrNotFound if the member is not in it.
func (s *Service) RemoveMember(ctx context.Context, by audit.Actor, groupID, memberID string) error {
	if !departments.ValidID(groupID) {
		return ErrNotFound
	}
	err := s.change(ctx, by, func(tx *sql.Tx, _ []Group) (*GroupChange, error) {
		g, err := groupIn(ctx, tx, groupID)
		if err != nil {
			return nil, err
		}
		if g.Kind != KindManual {
			return nil, ErrRuleGroup
		}
		if !departments.ValidID(memberID) {
			return nil, ErrNotFound
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM group_members WHERE group_id = ? AND member_id = ?`, groupID, memberID)
		if err != nil {
			return nil, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, ErrNotFound
		}
		if err := s.record(ctx, tx, by, ActionMemberRemove, groupID, map[string]string{"member": memberID}); err != nil {
			return nil, err
		}
		return &GroupChange{Action: ActionMemberRemove, GroupID: groupID, Kind: g.Kind, Members: []string{memberID}}, nil
	})
	if err != nil {
		return fmt.Errorf("groups: remove member from %s: %w", groupID, err)
	}
	return nil
}

// Preview returns how many members the rule would give a rule group
// today. It checks the rule as Create does (ValidationError with the same
// codes), computes the members as MembersOf does and writes and records
// nothing.
func (s *Service) Preview(ctx context.Context, rule []RuleLine) (int, error) {
	fields := map[string]string{}
	checkRuleShape(fields, rule)
	if len(fields) > 0 {
		return 0, &ValidationError{Fields: fields}
	}
	db := s.st.DB()
	if err := checkRule(ctx, db, rule); err != nil {
		return 0, fmt.Errorf("groups: preview: %w", err)
	}
	ids, err := membersOf(ctx, db, Group{Kind: KindRule, Rule: rule}, s.Today())
	if err != nil {
		return 0, fmt.Errorf("groups: preview: %w", err)
	}
	return len(ids), nil
}

// MemberIDs returns the ids of the members of the group groupID today, as
// MembersOf; ErrNotFound if there is no such group.
func (s *Service) MemberIDs(ctx context.Context, groupID string) ([]string, error) {
	return MembersOf(ctx, s.st.DB(), groupID, s.Today())
}

// checkRuleShape checks a rule without the database: one to MaxRuleLines
// lines, ids of the right shape, no fee type with sub-departments, no line
// twice.
func checkRuleShape(fields map[string]string, rule []RuleLine) {
	switch {
	case len(rule) == 0:
		fields["rule"] = departments.CodeRequired
		return
	case len(rule) > MaxRuleLines:
		fields["rule"] = departments.CodeTooMany
		return
	}
	for i, l := range rule {
		at := "rule." + strconv.Itoa(i) + "."
		if !departments.ValidID(l.DepartmentID) {
			fields[at+"department_id"] = departments.CodeUnknown
		}
		if l.FeeTypeID != "" && !departments.ValidID(l.FeeTypeID) {
			fields[at+"fee_type_id"] = departments.CodeUnknown
		}
		if l.FeeTypeID != "" && l.Subtree {
			fields[at+"subtree"] = departments.CodeInvalid
		}
		if slices.Contains(rule[:i], l) {
			fields["rule."+strconv.Itoa(i)] = CodeDuplicate
		}
	}
}

// checkRule checks in q (*sql.DB or *sql.Tx) that the departments and fee
// types of a rule exist and every fee type belongs to the department of
// its line.
func checkRule(ctx context.Context, q departments.Querier, rule []RuleLine) error {
	fields := map[string]string{}
	for i, l := range rule {
		at := "rule." + strconv.Itoa(i) + "."
		var exists bool
		if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM departments WHERE id = ?)`, l.DepartmentID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			fields[at+"department_id"] = departments.CodeUnknown
			continue
		}
		if l.FeeTypeID == "" {
			continue
		}
		var dept string
		err := q.QueryRowContext(ctx, `SELECT department_id FROM fee_types WHERE id = ?`, l.FeeTypeID).Scan(&dept)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			fields[at+"fee_type_id"] = departments.CodeUnknown
		case err != nil:
			return err
		case dept != l.DepartmentID:
			fields[at+"fee_type_id"] = departments.CodeOtherDepartment
		}
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

func writeRule(ctx context.Context, tx *sql.Tx, groupID string, rule []RuleLine) error {
	for i, l := range rule {
		var fee any
		if l.FeeTypeID != "" {
			fee = l.FeeTypeID
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO group_rules (group_id, position, department_id, subtree, fee_type_id) VALUES (?, ?, ?, ?, ?)`,
			groupID, i, l.DepartmentID, l.Subtree, fee); err != nil {
			return err
		}
	}
	return nil
}

// roleIDsDetails lists role ids for the entry group.delete: "role_ids"
// holds as many comma-separated ids as fit into one value, "role_ids_2"
// and on the rest; nil without any. roles.MaxGroupRoles keeps them few.
func roleIDsDetails(ids []string) map[string]string {
	if len(ids) == 0 {
		return nil
	}
	d := map[string]string{}
	key, n := "role_ids", 1
	for _, id := range ids {
		v := d[key]
		if v != "" && len(v)+1+len(id) > audit.MaxDetailValue {
			n++
			key = "role_ids_" + strconv.Itoa(n)
			v = ""
		}
		if v != "" {
			v += ","
		}
		d[key] = v + id
	}
	return d
}

// withSource adds source to the details d of an audit entry unless it is
// "".
func withSource(d map[string]string, source string) map[string]string {
	if source != "" {
		d["source"] = source
	}
	return d
}

// record appends an audit entry inside tx, so that the change and its
// entry are committed together or not at all.
func (s *Service) record(ctx context.Context, tx *sql.Tx, by audit.Actor, action, id string, details map[string]string) error {
	_, err := s.log.AppendTx(ctx, tx, audit.Entry{
		Actor:   by,
		Action:  action,
		Target:  audit.Target{Type: TargetGroup, ID: id},
		Details: details,
	})
	return err
}

// checkActor rejects an actor that cannot be recorded.
func checkActor(by audit.Actor) error {
	switch by.Type {
	case audit.ActorUser, audit.ActorModule, audit.ActorSystem:
	default:
		return errors.New("groups: unknown actor type")
	}
	if by.ID == "" {
		return errors.New("groups: actor id is empty")
	}
	return nil
}
