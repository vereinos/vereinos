// Package departments is the structure of the club: departments as a
// tree, their fee types and the memberships of members in departments
// with start and end (docs/konzept-vereinsstruktur.md, part 1).
//
// Every write goes through one function per kind: changeStructure for
// departments and fee types, changeMemberships for memberships. Both run
// the guard set for their kind (SetStructureGuard, SetMembershipGuard) in
// the writing transaction, after the write and before the commit, and
// record the change in the audit log in the same transaction. vos-core
// sets package rolereach as the guards (part 3): nobody gains a role bound
// to a group through the structure that they could not assign.
//
// Names of departments and fee types can hint at special categories of
// personal data (Art. 9 GDPR, e.g. a rehabilitation sports group) once
// they are tied to a member. They never appear in logs or audit entries;
// those name ids and field names only.
package departments

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/store"
)

// Audit log target types and actions.
const (
	TargetDepartment = "department"
	TargetMember     = "member"

	ActionCreate        = "department.create"
	ActionUpdate        = "department.update"
	ActionDelete        = "department.delete"
	ActionFeeTypeCreate = "fee_type.create"
	ActionFeeTypeUpdate = "fee_type.update"
	ActionFeeTypeDelete = "fee_type.delete"

	ActionMembershipAdd    = "member.department_add"
	ActionMembershipUpdate = "member.department_update"
	ActionMembershipRemove = "member.department_remove"
	ActionFeeChange        = "member.department_fee_change"

	// ReasonRetention is the detail "reason" of member.department_remove
	// written by PurgeExpired.
	ReasonRetention = "retention"
)

// systemActor is the actor of the retention purge.
var systemActor = audit.Actor{Type: audit.ActorSystem, ID: "departments"}

// Limits.
const (
	MaxNameLen        = 64
	MaxKeyLen         = 64
	MaxDepartments    = 200
	MaxDepth          = 5
	MaxFeeTypes       = 20
	MaxMemberships    = 50
	MaxRetentionYears = 10
)

// Field error codes.
const (
	CodeRequired        = "required"
	CodeTooLong         = "too_long"
	CodeInvalidChars    = "invalid_chars"
	CodeExists          = "exists"
	CodeUnknown         = "unknown"
	CodeCycle           = "cycle"
	CodeTooDeep         = "too_deep"
	CodeTooMany         = "too_many"
	CodeOtherDepartment = "other_department"
	CodeBeforeJoined    = "before_joined"
	CodeAfterLeft       = "after_left"
	CodeBeforeStart     = "before_start"
	CodeAfterEnd        = "after_end"
	CodeOverlap         = "overlap"
	CodeInvalidDate     = "invalid_date"
	CodeInvalid         = "invalid"
)

// Reasons of an InUseError.
const (
	InUseSubDepartments = "sub_departments"
	InUseFeeTypes       = "fee_types"
	InUseMemberships    = "memberships"
	// InUseGroupRules: a rule of a group (package groups) names the
	// department or fee type.
	InUseGroupRules = "group_rules"
	// InUseScopedRoles: a role is assigned with a scope for the department
	// (package roles, SetScopedRolesCheck).
	InUseScopedRoles = "scoped_roles"
)

var (
	// ErrNotFound means there is no department, fee type or membership
	// with the given id (for a membership: none of this member).
	ErrNotFound = errors.New("departments: not found")
	// ErrMemberNotFound means there is no member with the given id.
	ErrMemberNotFound = errors.New("departments: member not found")
)

// ValidationError lists the invalid fields with a code each. It never
// carries the rejected values.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("departments: invalid input in %d field(s)", len(e.Fields))
}

// ConflictError means a name or key is taken (HTTP 409 exists).
type ConflictError struct {
	Fields map[string]string
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("departments: %d field(s) taken", len(e.Fields))
}

// InUseError means a department or fee type is still in use and cannot be
// deleted (HTTP 409 in_use). Reason is one of the InUse constants.
type InUseError struct {
	Reason string
}

func (e *InUseError) Error() string { return "departments: in use: " + e.Reason }

// Department is a node of the tree. ParentID is "" at the top.
type Department struct {
	ID        string
	Key       string
	ParentID  string
	Name      string
	FeeTypes  []FeeType
	CreatedAt time.Time
	UpdatedAt time.Time
}

// FeeType is a named fee category of a department.
type FeeType struct {
	ID           string
	DepartmentID string
	Key          string
	Name         string
}

// NewDepartment holds the fields for Create. Key "" lets the service
// suggest one from the name; ParentID "" puts it at the top.
type NewDepartment struct {
	Name     string
	Key      string
	ParentID string
}

// DepartmentChanges holds the fields for Update; nil leaves a field as it
// is. ParentID pointing to "" moves the department to the top.
type DepartmentChanges struct {
	Name     *string
	Key      *string
	ParentID *string
}

// NewFeeType holds the fields for CreateFeeType; Key "" lets the service
// suggest one from the name.
type NewFeeType struct {
	Name string
	Key  string
}

// FeeTypeChanges holds the fields for UpdateFeeType; nil leaves a field as
// it is.
type FeeTypeChanges struct {
	Name *string
	Key  *string
}

// StructureKind names a change that can move rights in later parts.
type StructureKind string

const (
	StructureMove          StructureKind = "department_move"
	StructureDelete        StructureKind = "department_delete"
	StructureFeeTypeDelete StructureKind = "fee_type_delete"
)

// StructureChange is what the structure guard gets: the kind, the
// department (for a fee type the one it belongs to), the fee type for
// StructureFeeTypeDelete, and the old and new parent ("" at the top) for
// moves; for a deleted department OldParentID is its parent.
type StructureChange struct {
	Kind         StructureKind
	DepartmentID string
	FeeTypeID    string
	OldParentID  string
	NewParentID  string
}

// MembershipGuard runs in every transaction that writes memberships, after
// the write and before the commit, with by (the id of the actor), the
// member and all its memberships before and after. An error rolls back
// everything.
type MembershipGuard func(ctx context.Context, tx *sql.Tx, by, memberID string, before, after []Membership) error

// StructureGuard runs in every transaction that moves or deletes a
// department or deletes a fee type, after the write and before the commit.
// An error rolls back everything.
type StructureGuard func(ctx context.Context, tx *sql.Tx, by string, change StructureChange) error

// Service works on the department tables of the core store.
type Service struct {
	st              *store.Store
	log             *audit.Log
	retention       int
	now             func() time.Time
	membershipGuard MembershipGuard
	structureGuard  StructureGuard
	// scopedRoles backs InUseScopedRoles, see SetScopedRolesCheck.
	scopedRoles func(ctx context.Context, q Querier, departmentID string) (bool, error)
}

// New returns a service that erases ended memberships of active members
// retentionYears full calendar years after the year of their end (the
// setting member_retention_years) and records every change in log.
func New(st *store.Store, log *audit.Log, retentionYears int) (*Service, error) {
	if st == nil {
		return nil, errors.New("departments: store is nil")
	}
	if log == nil {
		return nil, errors.New("departments: audit log is nil")
	}
	if retentionYears < 0 || retentionYears > MaxRetentionYears {
		return nil, fmt.Errorf("departments: retention of %d years is outside 0–%d", retentionYears, MaxRetentionYears)
	}
	return &Service{st: st, log: log, retention: retentionYears, now: time.Now}, nil
}

// SetMembershipGuard sets the guard of every write of memberships. Call it
// before the service is used.
func (s *Service) SetMembershipGuard(g MembershipGuard) { s.membershipGuard = g }

// SetStructureGuard sets the guard of moving and deleting departments and
// deleting fee types. Call it before the service is used.
func (s *Service) SetStructureGuard(g StructureGuard) { s.structureGuard = g }

// SetScopedRolesCheck sets how Delete learns that a role is assigned with
// a scope for a department (roles.Service.DepartmentHasScopedRoles), so
// this package does not read the assignments. Without it the foreign key
// still refuses the deletion, only with a generic error. Call it before
// the service is used.
func (s *Service) SetScopedRolesCheck(check func(ctx context.Context, q Querier, departmentID string) (bool, error)) {
	s.scopedRoles = check
}

// today is the current date in the server's time zone, as members.Status.
func (s *Service) today() string { return s.now().Format(time.DateOnly) }

func (s *Service) timestamp() string { return s.now().UTC().Format(time.RFC3339) }

// tree is every department, read in the writing transaction.
type tree map[string]*Department

func loadTree(ctx context.Context, q Querier) (tree, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, key, parent_id, name, created_at, updated_at FROM departments`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	t := tree{}
	for rows.Next() {
		var d Department
		var parent sql.NullString
		var created, updated string
		if err := rows.Scan(&d.ID, &d.Key, &parent, &d.Name, &created, &updated); err != nil {
			return nil, err
		}
		d.ParentID = parent.String
		d.CreatedAt, _ = time.Parse(time.RFC3339, created)
		d.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
		t[d.ID] = &d
	}
	return t, rows.Err()
}

// depth is 1 for a department at the top.
func (t tree) depth(id string) int {
	n := 0
	for id != "" && n <= len(t) {
		n++
		id = t[id].ParentID
	}
	return n
}

// height is the number of levels of the subtree of id, 1 for a leaf.
func (t tree) height(id string) int {
	h := 1
	for _, d := range t {
		if d.ParentID == id {
			h = max(h, 1+t.height(d.ID))
		}
	}
	return h
}

// within reports whether id lies in the subtree of root (or is root).
func (t tree) within(id, root string) bool {
	for n := 0; id != "" && n <= len(t); n++ {
		if id == root {
			return true
		}
		id = t[id].ParentID
	}
	return false
}

// siblingNamed returns whether a child of parent other than self has name,
// compared without case.
func (t tree) siblingNamed(parent, self, name string) bool {
	for _, d := range t {
		if d.ParentID == parent && d.ID != self && strings.EqualFold(d.Name, name) {
			return true
		}
	}
	return false
}

// path returns the names from the top down to id.
func (t tree) path(id string) []string {
	var out []string
	for n := 0; id != "" && n <= len(t); n++ {
		d := t[id]
		if d == nil {
			break
		}
		out = append(out, d.Name)
		id = d.ParentID
	}
	slices.Reverse(out)
	return out
}

// changeStructure is the one way to write departments and fee types. fn
// runs in a transaction with the tree as it is there; it writes and
// records and returns the change for the structure guard, nil when the
// guard is not concerned.
func (s *Service) changeStructure(ctx context.Context, by audit.Actor, fn func(tx *sql.Tx, t tree) (*StructureChange, error)) error {
	return s.changeStructureIn(ctx, nil, by, fn)
}

// changeStructureIn is changeStructure in the caller's transaction tx, or
// in a transaction of its own if tx is nil.
func (s *Service) changeStructureIn(ctx context.Context, tx *sql.Tx, by audit.Actor, fn func(tx *sql.Tx, t tree) (*StructureChange, error)) error {
	if err := checkActor(by); err != nil {
		return err
	}
	if tx == nil {
		return s.st.Tx(ctx, func(tx *sql.Tx) error { return s.structureIn(ctx, tx, by, fn) })
	}
	return s.structureIn(ctx, tx, by, fn)
}

func (s *Service) structureIn(ctx context.Context, tx *sql.Tx, by audit.Actor, fn func(tx *sql.Tx, t tree) (*StructureChange, error)) error {
	t, err := loadTree(ctx, tx)
	if err != nil {
		return err
	}
	change, err := fn(tx, t)
	if err != nil {
		return err
	}
	if change != nil && s.structureGuard != nil {
		if err := s.structureGuard(ctx, tx, by.ID, *change); err != nil {
			return fmt.Errorf("structure guard: %w", err)
		}
	}
	return nil
}

// List returns all departments with their fee types, sorted by name.
func (s *Service) List(ctx context.Context) ([]Department, error) {
	return ListIn(ctx, s.st.DB())
}

// ListIn is List read in q (*sql.DB or *sql.Tx).
func ListIn(ctx context.Context, q Querier) ([]Department, error) {
	t, err := loadTree(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("departments: list: %w", err)
	}
	fees, err := loadFeeTypes(ctx, q, "")
	if err != nil {
		return nil, fmt.Errorf("departments: list: %w", err)
	}
	for _, f := range fees {
		if d := t[f.DepartmentID]; d != nil {
			d.FeeTypes = append(d.FeeTypes, f)
		}
	}
	out := make([]Department, 0, len(t))
	for _, d := range t {
		if d.FeeTypes == nil {
			d.FeeTypes = []FeeType{}
		}
		out = append(out, *d)
	}
	slices.SortFunc(out, func(a, b Department) int { return compareName(a.Name, a.ID, b.Name, b.ID) })
	return out, nil
}

func compareName(an, aid, bn, bid string) int {
	if c := strings.Compare(strings.ToLower(an), strings.ToLower(bn)); c != 0 {
		return c
	}
	return strings.Compare(aid, bid)
}

// loadFeeTypes returns the fee types of department (all with ""), sorted
// by name.
func loadFeeTypes(ctx context.Context, q Querier, department string) ([]FeeType, error) {
	query := `SELECT id, department_id, key, name FROM fee_types`
	var args []any
	if department != "" {
		query += ` WHERE department_id = ?`
		args = append(args, department)
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FeeType
	for rows.Next() {
		var f FeeType
		if err := rows.Scan(&f.ID, &f.DepartmentID, &f.Key, &f.Name); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b FeeType) int { return compareName(a.Name, a.ID, b.Name, b.ID) })
	return out, rows.Err()
}

// CurrentMembers returns per department how many members are in it today
// (directly, not through sub-departments). Departments without any are
// missing.
func (s *Service) CurrentMembers(ctx context.Context) (map[string]int, error) {
	rows, err := s.st.DB().QueryContext(ctx, `SELECT dm.department_id, count(DISTINCT dm.member_id)
		FROM department_memberships dm JOIN members m ON m.id = dm.member_id
		WHERE `+effectiveAt+` GROUP BY dm.department_id`, s.today())
	if err != nil {
		return nil, fmt.Errorf("departments: current members: %w", err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, fmt.Errorf("departments: current members: %w", err)
		}
		out[id] = n
	}
	return out, rows.Err()
}

// Create validates nd and stores a new department.
func (s *Service) Create(ctx context.Context, by audit.Actor, nd NewDepartment) (Department, error) {
	return s.create(ctx, nil, by, nd, "")
}

// CreateTx is Create in the caller's write transaction tx; a non-empty
// source goes into the details of the audit entry ("transport").
func (s *Service) CreateTx(ctx context.Context, tx *sql.Tx, by audit.Actor, nd NewDepartment, source string) (Department, error) {
	return s.create(ctx, tx, by, nd, source)
}

func (s *Service) create(ctx context.Context, tx *sql.Tx, by audit.Actor, nd NewDepartment, source string) (Department, error) {
	fields := map[string]string{}
	name := CheckName(fields, "name", nd.Name)
	key := strings.TrimSpace(nd.Key)
	if key != "" {
		CheckKey(fields, "key", key)
	}
	if nd.ParentID != "" && !ValidID(nd.ParentID) {
		fields["parent_id"] = CodeUnknown
	}
	if len(fields) > 0 {
		return Department{}, &ValidationError{Fields: fields}
	}
	ts := s.timestamp()
	d := Department{ID: NewID(), Name: name, ParentID: nd.ParentID, FeeTypes: []FeeType{}}
	d.CreatedAt, _ = time.Parse(time.RFC3339, ts)
	d.UpdatedAt = d.CreatedAt
	err := s.changeStructureIn(ctx, tx, by, func(tx *sql.Tx, t tree) (*StructureChange, error) {
		switch {
		case len(t) >= MaxDepartments:
			return nil, &ValidationError{Fields: map[string]string{"departments": CodeTooMany}}
		case d.ParentID != "" && t[d.ParentID] == nil:
			return nil, &ValidationError{Fields: map[string]string{"parent_id": CodeUnknown}}
		case t.depth(d.ParentID)+1 > MaxDepth:
			return nil, &ValidationError{Fields: map[string]string{"parent_id": CodeTooDeep}}
		}
		conflict := map[string]string{}
		if t.siblingNamed(d.ParentID, "", d.Name) {
			conflict["name"] = CodeExists
		}
		taken := func(k string) bool {
			for _, o := range t {
				if o.Key == k {
					return true
				}
			}
			return false
		}
		switch {
		case key == "":
			key = UniqueKey(SuggestKey(d.Name), taken)
		case taken(key):
			conflict["key"] = CodeExists
		}
		if len(conflict) > 0 {
			return nil, &ConflictError{Fields: conflict}
		}
		d.Key = key
		if _, err := tx.ExecContext(ctx, `INSERT INTO departments (id, key, parent_id, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			d.ID, d.Key, nullable(d.ParentID), d.Name, ts, ts); err != nil {
			return nil, err
		}
		changed := []string{"key", "name"}
		if d.ParentID != "" {
			changed = append(changed, "parent_id")
		}
		return nil, s.record(ctx, tx, by, ActionCreate, TargetDepartment, d.ID, withSource(map[string]string{"fields": strings.Join(changed, ",")}, source))
	})
	if err != nil {
		return Department{}, fmt.Errorf("departments: create: %w", err)
	}
	return d, nil
}

// Update renames a department, changes its key or moves it. Moving below
// itself or one of its sub-departments is a cycle; the deepest
// sub-department must stay within MaxDepth. If nothing changes, it writes
// and records nothing.
func (s *Service) Update(ctx context.Context, by audit.Actor, id string, c DepartmentChanges) (Department, error) {
	return s.update(ctx, nil, by, id, c, "")
}

// UpdateTx is Update in the caller's write transaction tx, with source as
// in CreateTx.
func (s *Service) UpdateTx(ctx context.Context, tx *sql.Tx, by audit.Actor, id string, c DepartmentChanges, source string) (Department, error) {
	return s.update(ctx, tx, by, id, c, source)
}

func (s *Service) update(ctx context.Context, tx *sql.Tx, by audit.Actor, id string, c DepartmentChanges, source string) (Department, error) {
	fields := map[string]string{}
	var name, key string
	if c.Name != nil {
		name = CheckName(fields, "name", *c.Name)
	}
	if c.Key != nil {
		key = strings.TrimSpace(*c.Key)
		CheckKey(fields, "key", key)
	}
	if c.ParentID != nil && *c.ParentID != "" && !ValidID(*c.ParentID) {
		fields["parent_id"] = CodeUnknown
	}
	if len(fields) > 0 {
		return Department{}, &ValidationError{Fields: fields}
	}
	if !ValidID(id) {
		return Department{}, ErrNotFound
	}
	var d Department
	err := s.changeStructureIn(ctx, tx, by, func(tx *sql.Tx, t tree) (*StructureChange, error) {
		cur := t[id]
		if cur == nil {
			return nil, ErrNotFound
		}
		d = *cur
		oldParent := d.ParentID
		var changed []string
		if c.ParentID != nil && *c.ParentID != d.ParentID {
			np := *c.ParentID
			switch {
			case np != "" && t[np] == nil:
				return nil, &ValidationError{Fields: map[string]string{"parent_id": CodeUnknown}}
			case np != "" && t.within(np, id):
				return nil, &ValidationError{Fields: map[string]string{"parent_id": CodeCycle}}
			case t.depth(np)+t.height(id) > MaxDepth:
				return nil, &ValidationError{Fields: map[string]string{"parent_id": CodeTooDeep}}
			}
			d.ParentID = np
			changed = append(changed, "parent_id")
		}
		if c.Name != nil && name != d.Name {
			d.Name = name
			changed = append(changed, "name")
		}
		conflict := map[string]string{}
		if t.siblingNamed(d.ParentID, id, d.Name) {
			conflict["name"] = CodeExists
		}
		if c.Key != nil && key != d.Key {
			for _, o := range t {
				if o.Key == key {
					conflict["key"] = CodeExists
				}
			}
			d.Key = key
			changed = append(changed, "key")
		}
		if len(changed) == 0 {
			return nil, nil
		}
		if len(conflict) > 0 {
			return nil, &ConflictError{Fields: conflict}
		}
		ts := s.timestamp()
		d.UpdatedAt, _ = time.Parse(time.RFC3339, ts)
		if _, err := tx.ExecContext(ctx, `UPDATE departments SET key = ?, parent_id = ?, name = ?, updated_at = ? WHERE id = ?`,
			d.Key, nullable(d.ParentID), d.Name, ts, id); err != nil {
			return nil, err
		}
		slices.Sort(changed)
		if err := s.record(ctx, tx, by, ActionUpdate, TargetDepartment, id, withSource(map[string]string{"fields": strings.Join(changed, ",")}, source)); err != nil {
			return nil, err
		}
		if d.ParentID == oldParent {
			return nil, nil
		}
		return &StructureChange{Kind: StructureMove, DepartmentID: id, OldParentID: oldParent, NewParentID: d.ParentID}, nil
	})
	if err != nil {
		return Department{}, fmt.Errorf("departments: update %s: %w", id, err)
	}
	var q Querier = s.st.DB()
	if tx != nil {
		q = tx
	}
	fees, err := loadFeeTypes(ctx, q, id)
	if err != nil {
		return Department{}, fmt.Errorf("departments: update %s: %w", id, err)
	}
	d.FeeTypes = fees
	if d.FeeTypes == nil {
		d.FeeTypes = []FeeType{}
	}
	return d, nil
}

// Delete removes a department without sub-departments, fee types,
// memberships and group rules naming it; otherwise it returns an
// InUseError naming the first of them it finds in this order.
func (s *Service) Delete(ctx context.Context, by audit.Actor, id string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	err := s.changeStructure(ctx, by, func(tx *sql.Tx, t tree) (*StructureChange, error) {
		d := t[id]
		if d == nil {
			return nil, ErrNotFound
		}
		for _, o := range t {
			if o.ParentID == id {
				return nil, &InUseError{Reason: InUseSubDepartments}
			}
		}
		for _, c := range []struct{ query, reason string }{
			{`SELECT EXISTS (SELECT 1 FROM fee_types WHERE department_id = ?)`, InUseFeeTypes},
			{`SELECT EXISTS (SELECT 1 FROM department_memberships WHERE department_id = ?)`, InUseMemberships},
			{`SELECT EXISTS (SELECT 1 FROM group_rules WHERE department_id = ?)`, InUseGroupRules},
		} {
			var used bool
			if err := tx.QueryRowContext(ctx, c.query, id).Scan(&used); err != nil {
				return nil, err
			}
			if used {
				return nil, &InUseError{Reason: c.reason}
			}
		}
		if s.scopedRoles != nil {
			used, err := s.scopedRoles(ctx, tx, id)
			if err != nil {
				return nil, err
			}
			if used {
				return nil, &InUseError{Reason: InUseScopedRoles}
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM departments WHERE id = ?`, id); err != nil {
			return nil, err
		}
		if err := s.record(ctx, tx, by, ActionDelete, TargetDepartment, id, nil); err != nil {
			return nil, err
		}
		return &StructureChange{Kind: StructureDelete, DepartmentID: id, OldParentID: d.ParentID}, nil
	})
	if err != nil {
		return fmt.Errorf("departments: delete %s: %w", id, err)
	}
	return nil
}

// CreateFeeType adds a fee type to the department departmentID
// (ErrNotFound if there is none).
func (s *Service) CreateFeeType(ctx context.Context, by audit.Actor, departmentID string, nf NewFeeType) (FeeType, error) {
	return s.createFeeType(ctx, nil, by, departmentID, nf, "")
}

// CreateFeeTypeTx is CreateFeeType in the caller's write transaction tx,
// with source as in CreateTx.
func (s *Service) CreateFeeTypeTx(ctx context.Context, tx *sql.Tx, by audit.Actor, departmentID string, nf NewFeeType, source string) (FeeType, error) {
	return s.createFeeType(ctx, tx, by, departmentID, nf, source)
}

func (s *Service) createFeeType(ctx context.Context, tx *sql.Tx, by audit.Actor, departmentID string, nf NewFeeType, source string) (FeeType, error) {
	fields := map[string]string{}
	name := CheckName(fields, "name", nf.Name)
	key := strings.TrimSpace(nf.Key)
	if key != "" {
		CheckKey(fields, "key", key)
	}
	if len(fields) > 0 {
		return FeeType{}, &ValidationError{Fields: fields}
	}
	if !ValidID(departmentID) {
		return FeeType{}, ErrNotFound
	}
	f := FeeType{ID: NewID(), DepartmentID: departmentID, Name: name}
	err := s.changeStructureIn(ctx, tx, by, func(tx *sql.Tx, t tree) (*StructureChange, error) {
		if t[departmentID] == nil {
			return nil, ErrNotFound
		}
		fees, err := loadFeeTypes(ctx, tx, departmentID)
		if err != nil {
			return nil, err
		}
		if len(fees) >= MaxFeeTypes {
			return nil, &ValidationError{Fields: map[string]string{"fee_types": CodeTooMany}}
		}
		conflict := map[string]string{}
		taken := func(k string) bool {
			return slices.ContainsFunc(fees, func(o FeeType) bool { return o.Key == k })
		}
		if slices.ContainsFunc(fees, func(o FeeType) bool { return strings.EqualFold(o.Name, name) }) {
			conflict["name"] = CodeExists
		}
		switch {
		case key == "":
			key = UniqueKey(SuggestKey(name), taken)
		case taken(key):
			conflict["key"] = CodeExists
		}
		if len(conflict) > 0 {
			return nil, &ConflictError{Fields: conflict}
		}
		f.Key = key
		ts := s.timestamp()
		if _, err := tx.ExecContext(ctx, `INSERT INTO fee_types (id, department_id, key, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			f.ID, f.DepartmentID, f.Key, f.Name, ts, ts); err != nil {
			return nil, err
		}
		return nil, s.record(ctx, tx, by, ActionFeeTypeCreate, TargetDepartment, departmentID, withSource(map[string]string{"fee_type": f.ID, "fields": "key,name"}, source))
	})
	if err != nil {
		return FeeType{}, fmt.Errorf("departments: create fee type: %w", err)
	}
	return f, nil
}

// feeTypeIn reads the fee type id inside tx; ErrNotFound if there is none.
func feeTypeIn(ctx context.Context, tx *sql.Tx, id string) (FeeType, error) {
	var f FeeType
	err := tx.QueryRowContext(ctx, `SELECT id, department_id, key, name FROM fee_types WHERE id = ?`, id).Scan(&f.ID, &f.DepartmentID, &f.Key, &f.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return FeeType{}, ErrNotFound
	}
	return f, err
}

// UpdateFeeType renames a fee type or changes its key. The department of
// the audit entry comes from the stored row.
func (s *Service) UpdateFeeType(ctx context.Context, by audit.Actor, id string, c FeeTypeChanges) (FeeType, error) {
	return s.updateFeeType(ctx, nil, by, id, c, "")
}

// UpdateFeeTypeTx is UpdateFeeType in the caller's write transaction tx,
// with source as in CreateTx.
func (s *Service) UpdateFeeTypeTx(ctx context.Context, tx *sql.Tx, by audit.Actor, id string, c FeeTypeChanges, source string) (FeeType, error) {
	return s.updateFeeType(ctx, tx, by, id, c, source)
}

func (s *Service) updateFeeType(ctx context.Context, tx *sql.Tx, by audit.Actor, id string, c FeeTypeChanges, source string) (FeeType, error) {
	fields := map[string]string{}
	var name, key string
	if c.Name != nil {
		name = CheckName(fields, "name", *c.Name)
	}
	if c.Key != nil {
		key = strings.TrimSpace(*c.Key)
		CheckKey(fields, "key", key)
	}
	if len(fields) > 0 {
		return FeeType{}, &ValidationError{Fields: fields}
	}
	if !ValidID(id) {
		return FeeType{}, ErrNotFound
	}
	var f FeeType
	err := s.changeStructureIn(ctx, tx, by, func(tx *sql.Tx, _ tree) (*StructureChange, error) {
		var err error
		if f, err = feeTypeIn(ctx, tx, id); err != nil {
			return nil, err
		}
		fees, err := loadFeeTypes(ctx, tx, f.DepartmentID)
		if err != nil {
			return nil, err
		}
		var changed []string
		conflict := map[string]string{}
		if c.Name != nil && name != f.Name {
			if slices.ContainsFunc(fees, func(o FeeType) bool { return o.ID != id && strings.EqualFold(o.Name, name) }) {
				conflict["name"] = CodeExists
			}
			f.Name = name
			changed = append(changed, "name")
		}
		if c.Key != nil && key != f.Key {
			if slices.ContainsFunc(fees, func(o FeeType) bool { return o.ID != id && o.Key == key }) {
				conflict["key"] = CodeExists
			}
			f.Key = key
			changed = append(changed, "key")
		}
		if len(changed) == 0 {
			return nil, nil
		}
		if len(conflict) > 0 {
			return nil, &ConflictError{Fields: conflict}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE fee_types SET key = ?, name = ?, updated_at = ? WHERE id = ?`, f.Key, f.Name, s.timestamp(), id); err != nil {
			return nil, err
		}
		slices.Sort(changed)
		return nil, s.record(ctx, tx, by, ActionFeeTypeUpdate, TargetDepartment, f.DepartmentID, withSource(map[string]string{"fee_type": id, "fields": strings.Join(changed, ",")}, source))
	})
	if err != nil {
		return FeeType{}, fmt.Errorf("departments: update fee type %s: %w", id, err)
	}
	return f, nil
}

// DeleteFeeType removes a fee type no membership and no group rule names,
// else it returns an InUseError.
func (s *Service) DeleteFeeType(ctx context.Context, by audit.Actor, id string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	err := s.changeStructure(ctx, by, func(tx *sql.Tx, _ tree) (*StructureChange, error) {
		f, err := feeTypeIn(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		for _, c := range []struct{ query, reason string }{
			{`SELECT EXISTS (SELECT 1 FROM department_memberships WHERE fee_type_id = ?)`, InUseMemberships},
			{`SELECT EXISTS (SELECT 1 FROM group_rules WHERE fee_type_id = ?)`, InUseGroupRules},
		} {
			var used bool
			if err := tx.QueryRowContext(ctx, c.query, id).Scan(&used); err != nil {
				return nil, err
			}
			if used {
				return nil, &InUseError{Reason: c.reason}
			}
		}
		if s.scopedRoles != nil {
			used, err := s.scopedRoles(ctx, tx, id)
			if err != nil {
				return nil, err
			}
			if used {
				return nil, &InUseError{Reason: InUseScopedRoles}
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM fee_types WHERE id = ?`, id); err != nil {
			return nil, err
		}
		if err := s.record(ctx, tx, by, ActionFeeTypeDelete, TargetDepartment, f.DepartmentID, map[string]string{"fee_type": id}); err != nil {
			return nil, err
		}
		return &StructureChange{Kind: StructureFeeTypeDelete, DepartmentID: f.DepartmentID, FeeTypeID: id}, nil
	})
	if err != nil {
		return fmt.Errorf("departments: delete fee type %s: %w", id, err)
	}
	return nil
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
func (s *Service) record(ctx context.Context, tx *sql.Tx, by audit.Actor, action, targetType, id string, details map[string]string) error {
	_, err := s.log.AppendTx(ctx, tx, audit.Entry{
		Actor:   by,
		Action:  action,
		Target:  audit.Target{Type: targetType, ID: id},
		Details: details,
	})
	return err
}

// checkActor rejects an actor that cannot be recorded.
func checkActor(by audit.Actor) error {
	switch by.Type {
	case audit.ActorUser, audit.ActorModule, audit.ActorSystem:
	default:
		return errors.New("departments: unknown actor type")
	}
	if by.ID == "" {
		return errors.New("departments: actor id is empty")
	}
	return nil
}

// CheckName trims v and records a field code if it is invalid; the rules
// are those of role names.
func CheckName(fields map[string]string, field, v string) string {
	v = strings.TrimSpace(v)
	switch {
	case v == "":
		fields[field] = CodeRequired
	case !utf8.ValidString(v) || strings.ContainsFunc(v, forbiddenRune):
		fields[field] = CodeInvalidChars
	case utf8.RuneCountInString(v) > MaxNameLen:
		fields[field] = CodeTooLong
	}
	return v
}

// forbiddenRune rejects control characters, line and paragraph separators
// and invisible format characters, like the member register does. Joiners
// (U+200C, U+200D) stay allowed; some scripts need them.
func forbiddenRune(r rune) bool {
	switch {
	case r == '\u200c', r == '\u200d':
		return false
	case unicode.IsControl(r), unicode.In(r, unicode.Zl, unicode.Zp, unicode.Cf):
		return true
	}
	return false
}

var keyPattern = regexp.MustCompile(`^[a-z0-9-]+$`)

// CheckKey records a field code if v is no valid key (a-z, 0-9, -, at most
// MaxKeyLen bytes).
func CheckKey(fields map[string]string, field, v string) {
	switch {
	case v == "":
		fields[field] = CodeRequired
	case len(v) > MaxKeyLen:
		fields[field] = CodeTooLong
	case !keyPattern.MatchString(v):
		fields[field] = CodeInvalidChars
	}
}

// transliteration covers the letters of the European languages the UI
// offers that do not reduce to a-z by themselves.
var transliteration = map[rune]string{
	'ä': "ae", 'ö': "oe", 'ü': "ue", 'ß': "ss", 'æ': "ae", 'ø': "oe", 'å': "aa", 'œ': "oe", 'þ': "th", 'ð': "d", 'ł': "l", 'đ': "d", 'ı': "i",
	'à': "a", 'á': "a", 'â': "a", 'ã': "a", 'ā': "a", 'ă': "a", 'ą': "a",
	'ç': "c", 'ć': "c", 'č': "c", 'ď': "d",
	'è': "e", 'é': "e", 'ê': "e", 'ë': "e", 'ē': "e", 'ė': "e", 'ę': "e", 'ě': "e",
	'ì': "i", 'í': "i", 'î': "i", 'ï': "i", 'ī': "i", 'į': "i",
	'ñ': "n", 'ń': "n", 'ň': "n", 'ņ': "n",
	'ò': "o", 'ó': "o", 'ô': "o", 'õ': "o", 'ō': "o", 'ő': "o",
	'ř': "r", 'ŕ': "r", 'ś': "s", 'š': "s", 'ș': "s", 'ş': "s", 'ť': "t", 'ț': "t", 'ţ': "t",
	'ù': "u", 'ú': "u", 'û': "u", 'ū': "u", 'ů': "u", 'ű': "u", 'ų': "u",
	'ý': "y", 'ÿ': "y", 'ź': "z", 'ż': "z", 'ž': "z", 'ģ': "g", 'ķ': "k", 'ļ': "l",
}

// SuggestKey derives a key from a name: lower case, common European
// letters transliterated, everything else a hyphen. A name without any
// usable letter gives "department".
func SuggestKey(name string) string { return SuggestKeyOr(name, "department") }

// SuggestKeyOr is SuggestKey with fallback for a name without any usable
// letter.
func SuggestKeyOr(name, fallback string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case 'a' <= r && r <= 'z', '0' <= r && r <= '9':
			b.WriteRune(r)
			dash = false
		case transliteration[r] != "":
			b.WriteString(transliteration[r])
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	k := strings.TrimRight(b.String(), "-")
	if len(k) > MaxKeyLen {
		k = strings.TrimRight(k[:MaxKeyLen], "-")
	}
	if k == "" {
		k = fallback
	}
	return k
}

// UniqueKey appends -2, -3, … to base until taken says no.
func UniqueKey(base string, taken func(string) bool) string {
	if !taken(base) {
		return base
	}
	for i := 2; ; i++ {
		suffix := fmt.Sprintf("-%d", i)
		k := base
		if len(k)+len(suffix) > MaxKeyLen {
			k = strings.TrimRight(k[:MaxKeyLen-len(suffix)], "-")
		}
		if !taken(k + suffix) {
			return k + suffix
		}
	}
}

func nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}

// NewID returns a random UUID version 4.
func NewID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails; crashes the program if the OS has no randomness
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ValidID checks the shape of a UUID (lower-case hex) so malformed ids are
// answered without a query.
func ValidID(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, c := range id {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f') {
				return false
			}
		}
	}
	return true
}
