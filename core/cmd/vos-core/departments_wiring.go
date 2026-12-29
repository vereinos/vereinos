package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/dataexport"
	"vereinos.org/vereinos/core/internal/departments"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/roles"
	"vereinos.org/vereinos/core/internal/server"
	"vereinos.org/vereinos/core/internal/store"
)

// newDepartments builds the club structure (docs/konzept-vereinsstruktur.md)
// and gives the member register its department filter, its scope checks
// and the membership of a new member, so members does not import
// departments.
func newDepartments(st *store.Store, log *audit.Log, retentionYears int, m *members.Service) (*departments.Service, error) {
	d, err := departments.New(st, log, retentionYears)
	if err != nil {
		return nil, err
	}
	m.SetDepartmentFilter(departmentFilter(d))
	m.SetScopeFilter(func(ctx context.Context, q members.Querier, deptIDs []string, day string) ([]string, error) {
		return departments.MembersInScope(ctx, q, deptIDs, day)
	})
	m.SetDepartmentsOf(d.DepartmentsOfMembers)
	m.SetMemberScope(func(ctx context.Context, q members.Querier, id string, deptIDs []string, day string) (bool, bool, error) {
		return departments.MemberScope(ctx, q, id, deptIDs, day)
	})
	m.SetAddMembership(addMembership(d))
	return d, nil
}

// addMembership adds the membership of a new member through the one
// service function for memberships, membership guard included, and hands
// a field error on as one of members.
func addMembership(d *departments.Service) members.AddMembershipFunc {
	return func(ctx context.Context, tx *sql.Tx, by audit.Actor, sc access.Scope, memberID, departmentID, feeTypeID, startedOn string) error {
		_, err := d.AddNewTx(ctx, tx, by, sc, memberID, departments.NewMembership{DepartmentID: departmentID, FeeTypeID: feeTypeID, StartedOn: startedOn})
		if verr := (*departments.ValidationError)(nil); errors.As(err, &verr) {
			return &members.ValidationError{Fields: verr.Fields}
		}
		return err
	}
}

// wireScopedRoles keeps a department with a role assigned with a scope
// from being deleted (409 in_use), without departments reading the
// assignments (part 4-i).
func wireScopedRoles(r *roles.Service, d *departments.Service) {
	d.SetScopedRolesCheck(func(ctx context.Context, q departments.Querier, id string) (bool, error) {
		return r.DepartmentHasScopedRoles(ctx, q, id)
	})
}

func departmentFilter(d *departments.Service) members.MemberFilter {
	return func(ctx context.Context, id string, subtree bool) ([]string, error) {
		ids, err := d.MemberIDs(ctx, id, subtree)
		if errors.Is(err, departments.ErrNotFound) {
			return nil, fmt.Errorf("%w: %w", members.ErrUnknownDepartment, err)
		}
		return ids, err
	}
}

// wireDepartments mounts the API of departments and fee types and the
// memberships of a member, a path below the member API.
func wireDepartments(d *departments.Service, authz access.Authorizer) ([]server.Option, error) {
	api, err := departments.NewHandler(d, authz)
	if err != nil {
		return nil, err
	}
	return []server.Option{
		server.WithAPI(departments.Prefix, api),
		server.WithAPI(departments.FeeTypesPrefix, api),
		server.WithAPI(departments.MemberPrefix, api),
	}, nil
}

// departmentsPurgeJob deletes ended memberships of active members past
// their retention; those of members who left go with the member.
func departmentsPurgeJob(d *departments.Service) purgeJob {
	return purgeJob{"department memberships", func(ctx context.Context) error { _, err := d.PurgeExpired(ctx); return err }}
}

// departmentsSection is core/department_memberships.json of the access
// report: the memberships of the member, with department path and fee
// type.
func departmentsSection(d *departments.Service) dataexport.Section {
	return dataexport.Section{Name: "department_memberships", Collect: func(ctx context.Context, p dataexport.Person) (any, []dataexport.SectionFile, error) {
		if p.MemberID == "" {
			return nil, nil, nil
		}
		e, err := d.ExportOf(ctx, p.MemberID)
		return e, nil, err
	}}
}

// The report counts the memberships.
var _ dataexport.Counted = (*departments.Export)(nil)

// scopedRoleExport is one entry of core/scoped_roles.json of the access
// report: a role the account holds for a department and its
// sub-departments, with the names as they are today.
type scopedRoleExport struct {
	Role           string    `json:"role"`
	RoleName       string    `json:"role_name"`
	Department     string    `json:"department"`
	DepartmentName string    `json:"department_name"`
	AssignedAt     time.Time `json:"assigned_at"`
}

// scopedRolesExport is core/scoped_roles.json; the report counts it.
type scopedRolesExport []scopedRoleExport

func (e scopedRolesExport) Counts() map[string]int { return map[string]int{"scoped_roles": len(e)} }

var _ dataexport.Counted = scopedRolesExport(nil)

// scopedRolesSection is core/scoped_roles.json of the access report: the
// roles the account holds with a scope (part 4-i).
func scopedRolesSection(r *roles.Service, d *departments.Service) dataexport.Section {
	return dataexport.Section{Name: "scoped_roles", AccountOnly: true, Collect: func(ctx context.Context, p dataexport.Person) (any, []dataexport.SectionFile, error) {
		as, err := r.ScopedOfPrincipal(ctx, p.AccountID)
		if err != nil || len(as) == 0 {
			return nil, nil, err
		}
		ds, err := d.List(ctx)
		if err != nil {
			return nil, nil, err
		}
		names := make(map[string]string, len(ds))
		for _, dep := range ds {
			names[dep.ID] = dep.Name
		}
		out := make(scopedRolesExport, 0, len(as))
		for _, a := range as {
			out = append(out, scopedRoleExport{Role: a.RoleID, RoleName: a.RoleName, Department: a.DepartmentID,
				DepartmentName: names[a.DepartmentID], AssignedAt: a.CreatedAt.UTC()})
		}
		return out, nil, nil
	}}
}
