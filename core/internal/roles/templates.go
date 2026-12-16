package roles

import (
	"slices"

	"github.com/vereinos/vereinos/core/internal/access"
)

// Template is a ready-made role of the core (docs/rollen.md,
// "Funktionsvorlagen"): its ID, the core rights it gives and whether it is
// meant to be given for one department only. Installed modules add the
// rights of their suggested role with the same ID (Catalog.HintRights),
// so the IDs are those the modules use in provides.role_hints.
type Template struct {
	ID     string
	Core   []access.Right
	Scoped bool
}

// SourceCoreTemplate is the Origin.Source of roles created or extended
// from a Template.
const SourceCoreTemplate = "core_template"

// templates are deliberately without technical rights (club.write,
// system.read, modules.manage, privacy.manage, ai.manage, terminal.use,
// mcp.use, transport.apply), guests.invite and members.birthdate: those
// stay with admin or roles of their own.
var templates = []Template{
	{ID: "vorstand", Core: []access.Right{
		access.MembersRead, access.MembersWrite,
		access.AccountsRead, access.AccountsInvite, access.AccountsManage,
		access.RolesRead, access.RolesWrite,
		access.GroupsRead, access.GroupsWrite,
		access.DepartmentsWrite,
		access.MailBroadcast, access.MailMandatory,
		access.CalendarManage,
	}},
	// The treasurer sees members only through the fee module (data
	// minimisation); every right comes from the finance modules.
	{ID: "kassenwart"},
	{ID: "schriftfuehrung", Core: []access.Right{
		access.MembersRead, access.MembersWrite,
		access.GroupsRead, access.GroupsWrite,
		access.MailBroadcast,
	}},
	{ID: "abteilungsleitung", Scoped: true, Core: []access.Right{
		access.MembersRead, access.MembersWrite, access.MailBroadcast,
	}},
	{ID: "abteilungskassierer"},
	{ID: "kassenpruefer"},
}

// Templates returns the ready-made roles in the order the UI shows them,
// as a copy.
func Templates() []Template {
	out := make([]Template, len(templates))
	for i, t := range templates {
		out[i] = Template{ID: t.ID, Core: slices.Clone(t.Core), Scoped: t.Scoped}
	}
	return out
}

// templateByID returns the template with the ID id.
func templateByID(id string) (Template, bool) {
	for _, t := range Templates() {
		if t.ID == id {
			return t, true
		}
	}
	return Template{}, false
}

// TemplateRights returns the rights of t with cat: its core rights and the
// rights the installed modules suggest for its ID, with every
// prerequisite, sorted, each once; empty when neither gives one.
func (c Catalog) TemplateRights(t Template) []access.Right {
	return c.WithRequirements(append(slices.Clone(t.Core), c.HintRights(t.ID)...))
}
