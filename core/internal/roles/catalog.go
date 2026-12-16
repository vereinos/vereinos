package roles

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/manifest"
)

// maxRightLen keeps every right short enough for an audit detail.
const maxRightLen = 128

// Catalog is the set of rights that roles may grant: the core rights plus
// the rights the given module manifests provide. The caller registers the
// manifests; the catalog never reads modules/ itself.
type Catalog struct {
	rights   []access.Right
	set      map[access.Right]bool
	groups   []Group
	requires map[access.Right][]access.Right
	// hints are the rights of provides.role_hints by role ID, over all
	// manifests; only HintRights reads them.
	hints map[string][]access.Right
}

// CoreGroup is the module ID of the group of core rights.
const CoreGroup = "core"

// Group is the core rights or the rights of one module, in catalog order.
// Name is the name of the module from its manifest (language → name); the
// core group has none, the UI names it.
type Group struct {
	Module string
	Name   map[string]string
	Rights []GroupRight
}

// GroupRight is a right of a group. Name is provides.right_names of the
// manifest (language → name), nil without one. Requires are its direct
// prerequisites: access.Requires for a core right, provides.right_requires
// for a module right.
type GroupRight struct {
	ID       access.Right
	Name     map[string]string
	Requires []access.Right
}

// NewCatalog returns the core rights followed by the provided rights of
// each manifest, in order. A right that appears twice is an error, so is a
// nil or invalid manifest.
func NewCatalog(ms ...*manifest.Manifest) (Catalog, error) {
	c := Catalog{set: map[access.Right]bool{}, requires: map[access.Right][]access.Right{}, hints: map[string][]access.Right{}}
	add := func(r access.Right) error {
		if r == "" || len(r) > maxRightLen {
			return fmt.Errorf("roles: right %q must have 1–%d characters", r, maxRightLen)
		}
		if c.set[r] {
			return fmt.Errorf("roles: right %q is registered twice", r)
		}
		c.set[r] = true
		c.rights = append(c.rights, r)
		return nil
	}
	core := Group{Module: CoreGroup}
	for _, r := range access.CoreRights() {
		if err := add(r); err != nil {
			return Catalog{}, err
		}
		c.requires[r] = access.Requires(r)
		core.Rights = append(core.Rights, GroupRight{ID: r})
	}
	c.groups = append(c.groups, core)
	for i, m := range ms {
		if m == nil {
			return Catalog{}, fmt.Errorf("roles: manifest %d is nil", i)
		}
		if err := m.Validate(); err != nil {
			return Catalog{}, fmt.Errorf("roles: manifest %q: %w", m.ID, err)
		}
		g := Group{Module: m.ID, Name: maps.Clone(m.Name)}
		if maps.Equal(m.Name, map[string]string{"en": m.ID}) {
			// The fallback of manifest.ParseInstalled: the editor shows
			// the ID anyway and would show it twice.
			g.Name = nil
		}
		for _, r := range m.Provides.Rights {
			if err := add(access.Right(r)); err != nil {
				return Catalog{}, fmt.Errorf("%w (module %q)", err, m.ID)
			}
			for _, q := range m.Provides.RightRequires[r] {
				c.requires[access.Right(r)] = append(c.requires[access.Right(r)], access.Right(q))
			}
			g.Rights = append(g.Rights, GroupRight{ID: access.Right(r), Name: maps.Clone(m.Provides.RightNames[r])})
		}
		if len(g.Rights) > 0 {
			c.groups = append(c.groups, g)
		}
		for _, h := range m.Provides.RoleHints {
			for _, r := range h.Rights {
				c.hints[h.Role] = append(c.hints[h.Role], access.Right(r))
			}
		}
	}
	return c, nil
}

// Rights returns all rights of the catalog in a new slice.
func (c Catalog) Rights() []access.Right { return slices.Clone(c.rights) }

// Groups returns the rights of the catalog by origin: the core first, then
// each module with rights in the order of NewCatalog. The result is a copy.
func (c Catalog) Groups() []Group {
	out := make([]Group, len(c.groups))
	for i, g := range c.groups {
		rights := make([]GroupRight, len(g.Rights))
		for j, r := range g.Rights {
			rights[j] = GroupRight{ID: r.ID, Name: maps.Clone(r.Name), Requires: c.Requires(r.ID)}
		}
		out[i] = Group{Module: g.Module, Name: maps.Clone(g.Name), Rights: rights}
	}
	return out
}

// Requires returns the direct prerequisites of r in a new slice, never
// nil: what a role that holds r must hold as well. A right outside the
// catalog has none.
func (c Catalog) Requires(r access.Right) []access.Right {
	out := slices.Clone(c.requires[r])
	if out == nil {
		out = []access.Right{}
	}
	return out
}

// WithRequirements returns rs with every prerequisite of its rights,
// also those of prerequisites, that is in the catalog: sorted, each once.
func (c Catalog) WithRequirements(rs []access.Right) []access.Right {
	out := slices.Clone(rs)
	for i := 0; i < len(out); i++ {
		for _, q := range c.requires[out[i]] {
			if c.set[q] && !slices.Contains(out, q) {
				out = append(out, q)
			}
		}
	}
	return normRights(out)
}

// HintRights returns the rights the registered modules suggest for the
// role ID role (provides.role_hints), over all modules, with every
// prerequisite: sorted, each once, never nil.
func (c Catalog) HintRights(role string) []access.Right {
	return c.WithRequirements(c.hints[role])
}

// missingRequirement reports whether next lacks a prerequisite of one of
// its rights that old did not lack already: the rule "no new gap". A gap
// (right, prerequisite) of a stored role may stay, so roles from before
// the prerequisites keep working; a prerequisite outside the catalog
// does not count. old is nil for a new role.
func (c Catalog) missingRequirement(next, old []access.Right) bool {
	for _, r := range next {
		for _, q := range c.requires[r] {
			if !c.set[q] || slices.Contains(next, q) {
				continue
			}
			if !slices.Contains(old, r) || slices.Contains(old, q) {
				return true
			}
		}
	}
	return false
}

// Has reports whether r is in the catalog.
func (c Catalog) Has(r access.Right) bool { return c.set[r] }

var errNoCatalog = errors.New("roles: catalog is empty, build it with NewCatalog")
