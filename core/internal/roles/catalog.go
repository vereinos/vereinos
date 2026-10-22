package roles

import (
	"errors"
	"fmt"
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
	for _, r := range access.CoreRights() {
		if err := add(r); err != nil {
			return Catalog{}, err
		}
	}
	for i, m := range ms {
		if m == nil {
			return Catalog{}, fmt.Errorf("roles: manifest %d is nil", i)
		}
		if err := m.Validate(); err != nil {
			return Catalog{}, fmt.Errorf("roles: manifest %q: %w", m.ID, err)
		}
		for _, r := range m.Provides.Rights {
			if err := add(access.Right(r)); err != nil {
				return Catalog{}, fmt.Errorf("%w (module %q)", err, m.ID)
			}
		}
	}
	return c, nil
}

// Rights returns all rights of the catalog in a new slice.
func (c Catalog) Rights() []access.Right { return slices.Clone(c.rights) }

// Has reports whether r is in the catalog.
func (c Catalog) Has(r access.Right) bool { return c.set[r] }

var errNoCatalog = errors.New("roles: catalog is empty, build it with NewCatalog")
