package clubexport

import (
	"context"
	"strconv"
	"strings"

	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/groups"
)

// GroupSource reads the groups of members (groups.Service). Every read is
// for the day Today gives, the day of the group pages of the web UI.
type GroupSource interface {
	List(ctx context.Context) ([]groups.Group, error)
	Counts(ctx context.Context, gs []groups.Group, day string) (map[string]int, error)
	Members(ctx context.Context, groupID, day string) ([]groups.Member, error)
	GroupNamesOf(ctx context.Context, memberIDs []string, day string) (map[string][]string, error)
	Today() string
}

// ruleSep joins the lines of a rule in one cell: " / " already separates
// the departments of a path, so the lines take "; " like the departments
// of a member.
const ruleSep = "; "

// ruleTexts are the texts of the lines of a rule in lang: the path of the
// department, with " (with sub-departments)" or " › <fee type>". A
// department or fee type that is gone shows as its id.
func ruleTexts(rule []groups.RuleLine, nodes map[string]departments.Node, lang string) []string {
	out := make([]string, 0, len(rule))
	for _, l := range rule {
		n, ok := nodes[l.DepartmentID]
		text := n.Path
		if !ok {
			text = l.DepartmentID
		}
		switch {
		case l.Subtree && lang == "en":
			text += " (with sub-departments)"
		case l.Subtree:
			text += " (mit Unterabteilungen)"
		case l.FeeTypeID != "":
			fee := l.FeeTypeID
			for _, f := range n.FeeTypes {
				if f.ID == l.FeeTypeID {
					fee = f.Name
				}
			}
			text += " › " + fee
		}
		out = append(out, text)
	}
	return out
}

// groupRows hands every group to emit with its rule in lang and its count
// today.
func (s *Service) groupRows(ctx context.Context, req Request, emit func(row) error) (string, error) {
	gs, err := s.groups.List(ctx)
	if err != nil {
		return stageRead, err
	}
	counts, err := s.groups.Counts(ctx, gs, s.groups.Today())
	if err != nil {
		return stageRead, err
	}
	nodes := map[string]departments.Node{}
	if s.depts != nil {
		structure, err := s.depts.Structure(ctx)
		if err != nil {
			return stageRead, err
		}
		for _, n := range structure {
			nodes[n.ID] = n
		}
	}
	for _, g := range gs {
		r := groupRow{g: g, count: counts[g.ID]}
		if g.Kind == groups.KindRule {
			r.rule = ruleTexts(g.Rule, nodes, req.Lang)
		}
		if err := emit(r); err != nil {
			return stageWrite, err
		}
	}
	return "", nil
}

// groupMemberRows hands every member of every group today to emit, the
// groups in the order of List, the members of one by name.
func (s *Service) groupMemberRows(ctx context.Context, emit func(row) error) (string, error) {
	gs, err := s.groups.List(ctx)
	if err != nil {
		return stageRead, err
	}
	day := s.groups.Today()
	for _, g := range gs {
		ms, err := s.groups.Members(ctx, g.ID, day)
		if err != nil {
			return stageRead, err
		}
		for _, m := range ms {
			if err := emit(groupMemberRow{g: g, m: m}); err != nil {
				return stageWrite, err
			}
		}
	}
	return "", nil
}

// groupCount is the number of groups, or with members the number of
// entries of all groups today.
func (s *Service) groupCount(ctx context.Context, members bool) (int, error) {
	gs, err := s.groups.List(ctx)
	if err != nil || !members {
		return len(gs), err
	}
	counts, err := s.groups.Counts(ctx, gs, s.groups.Today())
	n := 0
	for _, c := range counts {
		n += c
	}
	return n, err
}

// groupRow is a group with the texts of its rule (nil for a manual group)
// and the number of its members today.
type groupRow struct {
	g     groups.Group
	rule  []string
	count int
}

func (r groupRow) text(col string) string {
	switch col {
	case "id":
		return r.g.ID
	case "key":
		return r.g.Key
	case "name":
		return r.g.Name
	case "kind":
		return string(r.g.Kind)
	case "rule":
		return strings.Join(r.rule, ruleSep)
	case "count":
		return strconv.Itoa(r.count)
	}
	return ""
}

// json has the rule as a list of lines, null for a manual group, and the
// count as a number.
func (r groupRow) json(col string) any {
	switch col {
	case "rule":
		if r.rule == nil {
			return nil
		}
		return r.rule
	case "count":
		return r.count
	}
	return r.text(col)
}

// groupMemberRow is a member of a group today.
type groupMemberRow struct {
	g groups.Group
	m groups.Member
}

func (r groupMemberRow) text(col string) string {
	switch col {
	case "group_id":
		return r.g.ID
	case "group_key":
		return r.g.Key
	case "group":
		return r.g.Name
	case "source":
		return string(r.m.Source)
	case "member_id":
		return r.m.ID
	case "given_name":
		return r.m.GivenName
	case "family_name":
		return r.m.FamilyName
	case "added_at":
		return r.m.AddedAt
	}
	return ""
}

// json is null for added_at in a rule group.
func (r groupMemberRow) json(col string) any {
	if col == "added_at" && r.m.AddedAt == "" {
		return nil
	}
	return r.text(col)
}
