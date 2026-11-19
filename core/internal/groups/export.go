package groups

import (
	"context"
	"fmt"
	"slices"
)

// Export is the part of the access report (Art. 15 GDPR) on the groups of
// a member.
type Export struct {
	Groups []ExportGroup `json:"groups"`
}

// ExportGroup is a group of the member: every stored entry in a manual
// group (Source "manual", with AddedAt), and every rule group whose rule
// includes the member today (Source "rule", stored nowhere).
type ExportGroup struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Source  Kind   `json:"source"`
	AddedAt string `json:"added_at,omitempty"`
}

// Counts names the number for the report (dataexport.Counted).
func (e *Export) Counts() map[string]int {
	return map[string]int{"groups": len(e.Groups)}
}

// ExportOf returns the groups of the member memberID for its access
// report; a member that does not exist has none.
func (s *Service) ExportOf(ctx context.Context, memberID string) (*Export, error) {
	out := &Export{Groups: []ExportGroup{}}
	db := s.st.DB()
	rows, err := db.QueryContext(ctx, `SELECT g.id, g.name, gm.added_at FROM group_members gm JOIN groups g ON g.id = gm.group_id
		WHERE gm.member_id = ? ORDER BY g.name, g.id`, memberID)
	if err != nil {
		return nil, fmt.Errorf("groups: export: %w", err)
	}
	for rows.Next() {
		e := ExportGroup{Source: KindManual}
		if err := rows.Scan(&e.ID, &e.Name, &e.AddedAt); err != nil {
			rows.Close()
			return nil, fmt.Errorf("groups: export: %w", err)
		}
		out.Groups = append(out.Groups, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("groups: export: %w", err)
	}
	ids, err := GroupsOfMember(ctx, db, memberID, s.Today())
	if err != nil {
		return nil, err
	}
	all, err := loadGroups(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("groups: export: %w", err)
	}
	for _, g := range all {
		if g.Kind == KindRule && slices.Contains(ids, g.ID) {
			out.Groups = append(out.Groups, ExportGroup{ID: g.ID, Name: g.Name, Source: KindRule})
		}
	}
	return out, nil
}
