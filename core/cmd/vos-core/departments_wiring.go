package main

import (
	"context"
	"errors"
	"fmt"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/dataexport"
	"codeberg.org/oerm/vereinos/core/internal/departments"
	"codeberg.org/oerm/vereinos/core/internal/members"
	"codeberg.org/oerm/vereinos/core/internal/server"
	"codeberg.org/oerm/vereinos/core/internal/store"
)

// newDepartments builds the club structure (docs/konzept-vereinsstruktur.md)
// and gives the member register its department filter, so members does
// not import departments.
func newDepartments(st *store.Store, log *audit.Log, retentionYears int, m *members.Service) (*departments.Service, error) {
	d, err := departments.New(st, log, retentionYears)
	if err != nil {
		return nil, err
	}
	m.SetDepartmentFilter(departmentFilter(d))
	return d, nil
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
