package manifest

import (
	"regexp"
	"slices"
	"strings"
)

// GroupProvides is provides.group: pages of the module the core shows
// under a menu group it defines (package menugroup), such as "finanzen".
// The module only reports its pages; which groups exist and how they are
// shown is up to the core (sdk/topbar.md, sdk/nav.md).
type GroupProvides struct {
	ID    string      `json:"id"`
	Pages []GroupPage `json:"pages"`
}

// GroupPage is one page of provides.group: a path below the address of
// the module, its label in de and en, an optional symbol of <vos-nav> and
// its place among the pages of the module.
type GroupPage struct {
	Path  string     `json:"path"`
	Label GroupLabel `json:"label"`
	Icon  string     `json:"icon,omitempty"`
	Order int        `json:"order"`
}

// GroupLabel is the label of a group page; both languages are required.
type GroupLabel struct {
	DE string `json:"de"`
	EN string `json:"en"`
}

// Limits of provides.group.
const (
	MaxGroupPages     = 6
	MaxGroupPathLen   = 200
	MaxGroupLabelLen  = 40
	MaxGroupPageOrder = 999
)

var (
	groupIDPattern   = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)
	groupPathPattern = regexp.MustCompile(`^/[A-Za-z0-9/_.~-]*$`)
)

// GroupIcons are the symbols a group page may name: those of <vos-nav>
// (web/topbar/src/nav-icons.ts, sdk/nav.md).
var GroupIcons = []string{"home", "list", "map", "calendar", "chart", "people", "chat", "search", "add", "settings", "inventory", "drop", "description", "info", "more"}

// ValidGroupPath reports whether p can be the path of a group page: a
// path below the address of the module of at most MaxGroupPathLen
// characters, without "//" (which a browser would read as another host)
// and without a ".." segment.
func ValidGroupPath(p string) bool {
	if len(p) > MaxGroupPathLen || !groupPathPattern.MatchString(p) || strings.Contains(p, "//") {
		return false
	}
	return !slices.Contains(strings.Split(p, "/"), "..")
}

// validateGroup checks provides.group.
func (m *Manifest) validateGroup(fail func(format string, args ...any)) {
	g := m.Provides.Group
	if g == nil {
		return
	}
	if !groupIDPattern.MatchString(g.ID) {
		fail("provides.group.id %q: 2–32 characters, lowercase letters, digits and dashes, starting with a letter", g.ID)
	}
	if len(g.Pages) == 0 || len(g.Pages) > MaxGroupPages {
		fail("provides.group.pages: 1–%d pages, got %d", MaxGroupPages, len(g.Pages))
	}
	seen := make(map[string]bool, len(g.Pages))
	for i, p := range g.Pages {
		at := func(format string, args ...any) {
			fail("provides.group.pages[%d]: "+format, append([]any{i}, args...)...)
		}
		if !ValidGroupPath(p.Path) {
			at("path %q: must start with /, have at most %d characters of letters, digits, /, _, ., ~ and -, and contain neither // nor a .. segment", p.Path, MaxGroupPathLen)
		} else if seen[p.Path] {
			at("path %q is listed twice", p.Path)
		}
		seen[p.Path] = true
		for _, l := range [][2]string{{"de", p.Label.DE}, {"en", p.Label.EN}} {
			if !validLabel(l[1], MaxGroupLabelLen) {
				at("label %q: 1–%d characters, not only spaces, and no control or format characters", l[0], MaxGroupLabelLen)
			}
		}
		if p.Icon != "" && !slices.Contains(GroupIcons, p.Icon) {
			at("icon %q: one of %s", p.Icon, strings.Join(GroupIcons, ", "))
		}
		if p.Order < 0 || p.Order > MaxGroupPageOrder {
			at("order %d: must be 0–%d", p.Order, MaxGroupPageOrder)
		}
	}
}

// dropInvalidGroup removes a provides.group that breaks a rule, for
// ParseInstalled: the module then shows its pages under no group.
func (m *Manifest) dropInvalidGroup() []string {
	if m.Provides.Group == nil {
		return nil
	}
	bad := false
	m.validateGroup(func(string, ...any) { bad = true })
	if !bad {
		return nil
	}
	m.Provides.Group = nil
	return []string{"provides.group"}
}
