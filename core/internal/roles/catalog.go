package roles

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
)

// maxRightLen keeps every right short enough for an audit detail.
const maxRightLen = 128

// Catalog is the set of rights that roles may grant: the core rights plus
// the rights the given module manifests provide. The caller registers the
// manifests; the catalog never reads modules/ itself.
type Catalog struct {
	rights []access.Right
	set    map[access.Right]bool
	groups []Group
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
// manifest (language → name), nil without one.
type GroupRight struct {
	ID   access.Right
	Name map[string]string
}

// NewCatalog returns the core rights followed by the provided rights of
// each manifest, in order. A right that appears twice is an error, so is a
// nil or invalid manifest.
func NewCatalog(ms ...*manifest.Manifest) (Catalog, error) {
	c := Catalog{set: map[access.Right]bool{}}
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
			g.Rights = append(g.Rights, GroupRight{ID: access.Right(r), Name: maps.Clone(m.Provides.RightNames[r])})
		}
		if len(g.Rights) > 0 {
			c.groups = append(c.groups, g)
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
			rights[j] = GroupRight{ID: r.ID, Name: maps.Clone(r.Name)}
		}
		out[i] = Group{Module: g.Module, Name: maps.Clone(g.Name), Rights: rights}
	}
	return out
}

// Has reports whether r is in the catalog.
func (c Catalog) Has(r access.Right) bool { return c.set[r] }

var errNoCatalog = errors.New("roles: catalog is empty, build it with NewCatalog")
