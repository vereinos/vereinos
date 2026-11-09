package roles

import (
	"context"
	"errors"
	"fmt"
)

// MaxAssignments is the most assignments one ListAssignments returns.
const MaxAssignments = 500

// Assignment is a role held by a principal, with the name of the member
// behind its account. MemberID, GivenName and FamilyName are empty for an
// account without a member and for a principal without an account.
type Assignment struct {
	RoleID      string
	RoleName    string
	PrincipalID string
	MemberID    string
	GivenName   string
	FamilyName  string
}

// ListAssignments returns at most limit assignments from offset, sorted by
// role, family name, given name and principal. Like accountState it reads
// accounts.member_id and the names of members without importing package
// auth or members.
func (s *Service) ListAssignments(ctx context.Context, limit, offset int) ([]Assignment, error) {
	if limit < 1 || limit > MaxAssignments || offset < 0 {
		return nil, errors.New("roles: list assignments: limit or offset out of range")
	}
	rows, err := s.st.DB().QueryContext(ctx,
		`SELECT a.role_id, r.name, a.principal_id, IFNULL(m.id, ''), IFNULL(m.given_name, ''), IFNULL(m.family_name, '')
		 FROM role_assignments a
		 JOIN roles r ON r.id = a.role_id
		 LEFT JOIN accounts c ON c.id = a.principal_id
		 LEFT JOIN members m ON m.id = c.member_id
		 ORDER BY a.role_id, IFNULL(m.family_name, ''), IFNULL(m.given_name, ''), a.principal_id
		 LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("roles: list assignments: %w", err)
	}
	defer rows.Close()
	out := []Assignment{}
	for rows.Next() {
		var a Assignment
		if err := rows.Scan(&a.RoleID, &a.RoleName, &a.PrincipalID, &a.MemberID, &a.GivenName, &a.FamilyName); err != nil {
			return nil, fmt.Errorf("roles: list assignments: %w", err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("roles: list assignments: %w", err)
	}
	return out, nil
}

// CountAssignments returns how many assignments there are.
func (s *Service) CountAssignments(ctx context.Context) (int, error) {
	var n int
	if err := s.st.DB().QueryRowContext(ctx, `SELECT count(*) FROM role_assignments`).Scan(&n); err != nil {
		return 0, fmt.Errorf("roles: count assignments: %w", err)
	}
	return n, nil
}
