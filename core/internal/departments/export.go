package departments

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Export is the part of the access report (Art. 15 GDPR) on the
// department memberships of a member.
type Export struct {
	Memberships []ExportMembership `json:"department_memberships"`
}

// ExportMembership is one membership with the path of its department and
// the name of its fee type, as the member can read them.
type ExportMembership struct {
	ID         string `json:"id"`
	Department string `json:"department"`
	FeeType    string `json:"fee_type,omitempty"`
	StartedOn  string `json:"started_on"`
	EndedOn    string `json:"ended_on,omitempty"`
	Status     Status `json:"status"`
}

// Counts names the number for the report (dataexport.Counted).
func (e *Export) Counts() map[string]int {
	return map[string]int{"department_memberships": len(e.Memberships)}
}

// ExportOf returns the memberships of the member memberID for its access
// report; a member that does not exist has none.
func (s *Service) ExportOf(ctx context.Context, memberID string) (*Export, error) {
	out := &Export{Memberships: []ExportMembership{}}
	ms, err := s.Memberships(ctx, memberID)
	if err != nil {
		if errors.Is(err, ErrMemberNotFound) {
			return out, nil
		}
		return nil, err
	}
	if len(ms) == 0 {
		return out, nil
	}
	db := s.st.DB()
	t, err := loadTree(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("departments: export: %w", err)
	}
	fees, err := loadFeeTypes(ctx, db, "")
	if err != nil {
		return nil, fmt.Errorf("departments: export: %w", err)
	}
	feeName := map[string]string{}
	for _, f := range fees {
		feeName[f.ID] = f.Name
	}
	for _, m := range ms {
		out.Memberships = append(out.Memberships, ExportMembership{
			ID: m.ID, Department: strings.Join(t.path(m.DepartmentID), " / "), FeeType: feeName[m.FeeTypeID],
			StartedOn: m.StartedOn, EndedOn: m.EndedOn, Status: m.Status,
		})
	}
	return out, nil
}
