package mcp

import (
	"context"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/members"
)

// tool is a tool of the core or of a module. Beside core.mcp.use it may
// need right.
type tool struct {
	name  string
	right access.Right
	add   func(s *Service, srv *sdk.Server, c *caller)
	// module is set for a tool of a module.
	module *moduleTool
}

// catalog are all tools of the core, in the order of tools/list.
var catalog = []tool{
	{name: "club_info", add: addClubInfo},
	{name: "whoami", add: addWhoami},
	{name: "member_statistics", right: access.MembersRead, add: addMemberStatistics},
}

// allowedTools returns the tools accountID may use now: those of the
// core, then those of the active modules whose right the account holds.
func (s *Service) allowedTools(ctx context.Context, accountID string) ([]tool, error) {
	mods, err := s.moduleTools(ctx)
	if err != nil {
		return nil, err
	}
	all := slices.Clone(catalog)
	for _, mt := range mods {
		all = append(all, tool{name: mt.name(), right: access.Right(mt.tool.Right), module: &mt,
			add: func(s *Service, srv *sdk.Server, c *caller) { s.addModuleTool(srv, c, mt) }})
	}
	out := make([]tool, 0, len(all))
	for _, t := range all {
		if t.right != "" {
			ok, err := s.opts.Rights.HasRight(ctx, accountID, t.right)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		}
		out = append(out, t)
	}
	return out, nil
}

// mayCall checks again at the call: account active, core.mcp.use and the
// right of the tool. The list the client saw may be older.
func (s *Service) mayCall(ctx context.Context, accountID string, right access.Right) (bool, error) {
	if _, active, err := s.activeAccount(ctx, accountID); err != nil || !active {
		return false, err
	}
	for _, r := range []access.Right{access.MCPUse, right} {
		if r == "" {
			continue
		}
		ok, err := s.opts.Rights.HasRight(ctx, accountID, r)
		if err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// addTool registers a reading tool whose handler checks the rights again,
// records the call with its outcome and never returns data on an error.
func addTool[In, Out any](s *Service, srv *sdk.Server, c *caller, t *sdk.Tool, right access.Right, run func(ctx context.Context, c *caller, in In) (Out, error)) {
	t.Annotations = &sdk.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: new(false), Title: t.Annotations.Title}
	sdk.AddTool(srv, t, func(ctx context.Context, _ *sdk.CallToolRequest, in In) (*sdk.CallToolResult, Out, error) {
		var zero Out
		ok, err := s.mayCall(ctx, c.account, right)
		if err != nil {
			s.logger.ErrorContext(ctx, "mcp: tool: rights", "tool", t.Name, "err", err)
			s.recordCall(ctx, c, t.Name, "", OutcomeError)
			return nil, zero, errFailed
		}
		if !ok {
			s.recordCall(ctx, c, t.Name, "", OutcomeDenied)
			return nil, zero, errDenied
		}
		out, err := run(ctx, c, in)
		if err != nil {
			s.logger.ErrorContext(ctx, "mcp: tool failed", "tool", t.Name, "err", err)
			s.recordCall(ctx, c, t.Name, "", OutcomeError)
			return nil, zero, errFailed
		}
		s.recordCall(ctx, c, t.Name, "", OutcomeOK)
		return nil, out, nil
	})
}

type noInput struct{}

// ClubInfo is the result of club_info.
type ClubInfo struct {
	Name        string `json:"name" jsonschema:"name of the club"`
	CoreVersion string `json:"core_version" jsonschema:"version of the VereinOS core"`
}

func addClubInfo(s *Service, srv *sdk.Server, c *caller) {
	addTool(s, srv, c, &sdk.Tool{
		Name:        "club_info",
		Description: "Name of the club and version of its VereinOS installation.",
		Annotations: &sdk.ToolAnnotations{Title: "Club info"},
	}, "", func(ctx context.Context, _ *caller, _ noInput) (ClubInfo, error) {
		name, err := s.opts.ClubName(ctx)
		return ClubInfo{Name: name, CoreVersion: s.opts.Version}, err
	})
}

// Whoami is the result of whoami.
type Whoami struct {
	DisplayName string   `json:"display_name" jsonschema:"display name of the signed-in account"`
	Rights      []string `json:"rights" jsonschema:"core rights the account holds, such as core.members.read"`
}

func addWhoami(s *Service, srv *sdk.Server, c *caller) {
	addTool(s, srv, c, &sdk.Tool{
		Name:        "whoami",
		Description: "The own account: display name and the core rights it holds in the club.",
		Annotations: &sdk.ToolAnnotations{Title: "Who am I"},
	}, "", func(ctx context.Context, c *caller, _ noInput) (Whoami, error) {
		_, rights, err := s.opts.Rights.CoreGrants(ctx, c.account)
		if err != nil {
			return Whoami{}, err
		}
		out := Whoami{DisplayName: c.name, Rights: make([]string, 0, len(rights))}
		for _, r := range rights {
			out.Rights = append(out.Rights, string(r))
		}
		return out, nil
	})
}

// MemberStatistics is the result of member_statistics: numbers only.
type MemberStatistics struct {
	Active int `json:"active" jsonschema:"members who have not left"`
	Left   int `json:"left" jsonschema:"members who have left and are not yet erased"`
	Total  int `json:"total" jsonschema:"all members the club keeps"`
}

func addMemberStatistics(s *Service, srv *sdk.Server, c *caller) {
	addTool(s, srv, c, &sdk.Tool{
		Name:        "member_statistics",
		Description: "Number of members of the club by status (active, left). Numbers only, no names.",
		Annotations: &sdk.ToolAnnotations{Title: "Member statistics"},
	}, access.MembersRead, func(ctx context.Context, _ *caller, _ noInput) (MemberStatistics, error) {
		var out MemberStatistics
		var err error
		if out.Active, err = s.opts.Members.Count(ctx, members.StatusActive); err != nil {
			return MemberStatistics{}, err
		}
		if out.Left, err = s.opts.Members.Count(ctx, members.StatusLeft); err != nil {
			return MemberStatistics{}, err
		}
		out.Total = out.Active + out.Left
		return out, nil
	})
}
