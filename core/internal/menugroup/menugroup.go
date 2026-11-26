// Package menugroup holds the menu groups of the core: fixed groups such
// as "Finanzen" under which modules report pages (provides.group). The
// app grid of the top bar shows one tile per group and <vos-nav group>
// the pages of all modules of the group the account may see
// (sdk/topbar.md, sdk/nav.md). Modules cannot add groups; a group the
// core does not know is ignored. Not to be confused with package groups,
// the groups of members.
package menugroup

// Group is one menu group.
type Group struct {
	ID string
	// Anchor is the module the group needs: without its surface the core
	// shows the group nowhere.
	Anchor string
	// Name is the name of the group in de and en.
	Name map[string]string
}

var groups = []Group{
	{ID: "finanzen", Anchor: "finanzen", Name: map[string]string{"de": "Finanzen", "en": "Finances"}},
}

// All returns the groups in their fixed order.
func All() []Group {
	out := make([]Group, len(groups))
	for i, g := range groups {
		out[i] = Group{ID: g.ID, Anchor: g.Anchor, Name: map[string]string{"de": g.Name["de"], "en": g.Name["en"]}}
	}
	return out
}

// Known reports whether the core knows the group id.
func Known(id string) bool {
	for _, g := range groups {
		if g.ID == id {
			return true
		}
	}
	return false
}
