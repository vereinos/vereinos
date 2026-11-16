package departments

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// PathSep joins the names of a path, from the top down: "Fußball / Jugend".
const PathSep = " / "

// Node is a department with its path, for export and import.
type Node struct {
	Department
	Path string
}

// Structure returns every department with its path and fee types, sorted
// by path (without case).
func (s *Service) Structure(ctx context.Context) ([]Node, error) {
	list, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	t := tree{}
	for i := range list {
		t[list[i].ID] = &list[i]
	}
	out := make([]Node, 0, len(list))
	for _, d := range list {
		out = append(out, Node{Department: d, Path: strings.Join(t.path(d.ID), PathSep)})
	}
	slices.SortFunc(out, func(a, b Node) int { return compareName(a.Path, a.ID, b.Path, b.ID) })
	return out, nil
}

// Scope selects memberships by their status today.
type Scope string

const (
	ScopeCurrent Scope = "current"
	ScopePast    Scope = "past"
	ScopeAll     Scope = "all"
)

// futureAt is the condition "membership dm of member m starts after the
// day ?1, before a leaving" (StatusFuture).
const futureAt = `dm.started_on > ?1 AND (m.left_on IS NULL OR dm.started_on < m.left_on)`

// scopeWhere is the condition of scope on the day ?1.
func scopeWhere(scope Scope) string {
	switch scope {
	case ScopeCurrent:
		return effectiveAt
	case ScopePast:
		return `NOT (` + effectiveAt + `) AND NOT (` + futureAt + `)`
	}
	// Names ?1 all the same, so every scope takes the same arguments.
	return `?1 = ?1`
}

// MembershipRow is a membership with the name of its member, the name and
// path of its department and the name of its fee type ("" without).
type MembershipRow struct {
	MemberID   string
	GivenName  string
	FamilyName string
	Department string
	Path       string
	FeeType    string
	StartedOn  string
	EndedOn    string
	Status     Status
}

// MembershipRows returns a page of the memberships in scope, by family
// name, given name, member, start and id.
func (s *Service) MembershipRows(ctx context.Context, scope Scope, limit, offset int) ([]MembershipRow, error) {
	db := s.st.DB()
	t, err := loadTree(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("departments: membership rows: %w", err)
	}
	fees, err := loadFeeTypes(ctx, db, "")
	if err != nil {
		return nil, fmt.Errorf("departments: membership rows: %w", err)
	}
	feeName := map[string]string{}
	for _, f := range fees {
		feeName[f.ID] = f.Name
	}
	today := s.today()
	rows, err := db.QueryContext(ctx, `SELECT dm.member_id, m.given_name, m.family_name, dm.department_id, dm.fee_type_id, dm.started_on, dm.ended_on, m.left_on
		FROM department_memberships dm JOIN members m ON m.id = dm.member_id
		WHERE `+scopeWhere(scope)+`
		ORDER BY m.family_name COLLATE NOCASE, m.given_name COLLATE NOCASE, dm.member_id, dm.started_on, dm.id
		LIMIT ?2 OFFSET ?3`, today, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("departments: membership rows: %w", err)
	}
	defer rows.Close()
	out := []MembershipRow{}
	for rows.Next() {
		var r MembershipRow
		var dept string
		var fee, ended, left sql.NullString
		if err := rows.Scan(&r.MemberID, &r.GivenName, &r.FamilyName, &dept, &fee, &r.StartedOn, &ended, &left); err != nil {
			return nil, fmt.Errorf("departments: membership rows: %w", err)
		}
		r.EndedOn = ended.String
		r.FeeType = feeName[fee.String]
		if d := t[dept]; d != nil {
			r.Department = d.Name
		}
		r.Path = strings.Join(t.path(dept), PathSep)
		r.Status = statusOn(today, r.StartedOn, r.EndedOn, left.String)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("departments: membership rows: %w", err)
	}
	return out, nil
}

// CountMemberships returns how many memberships are in scope.
func (s *Service) CountMemberships(ctx context.Context, scope Scope) (int, error) {
	var n int
	err := s.st.DB().QueryRowContext(ctx, `SELECT count(*) FROM department_memberships dm JOIN members m ON m.id = dm.member_id
		WHERE `+scopeWhere(scope), s.today()).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("departments: count memberships: %w", err)
	}
	return n, nil
}

// CurrentPaths returns per member of memberIDs the paths of the
// departments it is in today, sorted; members without any are missing.
func (s *Service) CurrentPaths(ctx context.Context, memberIDs []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(memberIDs) == 0 {
		return out, nil
	}
	ids, err := json.Marshal(memberIDs)
	if err != nil {
		return nil, err
	}
	db := s.st.DB()
	t, err := loadTree(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("departments: current paths: %w", err)
	}
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT dm.member_id, dm.department_id FROM department_memberships dm JOIN members m ON m.id = dm.member_id
		WHERE `+effectiveAt+` AND dm.member_id IN (SELECT value FROM json_each(?2))`, s.today(), string(ids))
	if err != nil {
		return nil, fmt.Errorf("departments: current paths: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var member, dept string
		if err := rows.Scan(&member, &dept); err != nil {
			return nil, fmt.Errorf("departments: current paths: %w", err)
		}
		out[member] = append(out[member], strings.Join(t.path(dept), PathSep))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("departments: current paths: %w", err)
	}
	for _, p := range out {
		slices.SortFunc(p, func(a, b string) int { return compareName(a, "", b, "") })
	}
	return out, nil
}

// ImportView is what the import of the member list needs of the structure:
// the departments with paths and fee types, and which members have ever
// been in which department and since when the earliest.
type ImportView struct {
	nodes []Node
	in    map[string]map[string]bool
	first map[string]string
}

// ImportView reads the structure and all memberships once.
func (s *Service) ImportView(ctx context.Context) (*ImportView, error) {
	nodes, err := s.Structure(ctx)
	if err != nil {
		return nil, err
	}
	v := &ImportView{nodes: nodes, in: map[string]map[string]bool{}, first: map[string]string{}}
	rows, err := s.st.DB().QueryContext(ctx, `SELECT member_id, department_id, started_on FROM department_memberships`)
	if err != nil {
		return nil, fmt.Errorf("departments: import view: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var member, dept, started string
		if err := rows.Scan(&member, &dept, &started); err != nil {
			return nil, fmt.Errorf("departments: import view: %w", err)
		}
		if v.in[member] == nil {
			v.in[member] = map[string]bool{}
		}
		v.in[member][dept] = true
		if f := v.first[member]; f == "" || started < f {
			v.first[member] = started
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("departments: import view: %w", err)
	}
	return v, nil
}

// Errors of ImportView.Resolve and ImportView.FeeType.
var (
	ErrUnknownDepartment   = errors.New("departments: unknown department")
	ErrAmbiguousDepartment = errors.New("departments: ambiguous department")
	ErrUnknownFeeType      = errors.New("departments: unknown fee type")
)

// Resolve finds the department a cell names: by its path ("A / B", spaces
// around the slashes and case do not count) or by its name, which must
// then be unique.
func (v *ImportView) Resolve(text string) (string, error) {
	text = strings.TrimSpace(text)
	var byPath, byName []string
	want := foldPath(text)
	for _, n := range v.nodes {
		if foldPath(n.Path) == want {
			byPath = append(byPath, n.ID)
		}
		if strings.EqualFold(n.Name, text) {
			byName = append(byName, n.ID)
		}
	}
	switch {
	case len(byPath) == 1:
		return byPath[0], nil
	case len(byName) == 1:
		return byName[0], nil
	case len(byPath) > 1 || len(byName) > 1:
		return "", ErrAmbiguousDepartment
	}
	return "", ErrUnknownDepartment
}

// foldPath lowers a path and drops the spaces around its slashes.
func foldPath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = strings.ToLower(strings.TrimSpace(s))
	}
	return strings.Join(parts, "/")
}

// FeeType finds the fee type of department a cell names by name or key,
// without case.
func (v *ImportView) FeeType(department, text string) (string, error) {
	text = strings.TrimSpace(text)
	for _, n := range v.nodes {
		if n.ID != department {
			continue
		}
		for _, f := range n.FeeTypes {
			if strings.EqualFold(f.Name, text) || strings.EqualFold(f.Key, text) {
				return f.ID, nil
			}
		}
	}
	return "", ErrUnknownFeeType
}

// HasAny reports whether the member has ever been in the department.
func (v *ImportView) HasAny(memberID, department string) bool { return v.in[memberID][department] }

// FirstStart is the earliest start of a membership of the member, "" if it
// has none.
func (v *ImportView) FirstStart(memberID string) string { return v.first[memberID] }
