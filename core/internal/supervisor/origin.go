package supervisor

import "path/filepath"

// Origins of an installed module (State.Origin, ModuleStatus.Origin). Only
// the supervisor decides them, from how it got manifest and image: no
// manifest, catalog or request names one.
const (
	// OriginUnknown: installed or last updated by a supervisor that did
	// not store an origin.
	OriginUnknown = ""
	// OriginCatalog: manifest from the catalog, image pulled and checked
	// by the digest the catalog pins.
	OriginCatalog = "catalog"
	// OriginManual: installed by hand (install --manifest).
	OriginManual = "manual"
	// OriginUnverified: a catalog entry, but nothing confirms where the
	// image comes from: --no-pull, or a catalog or trust anchor of one's
	// own on the command line.
	OriginUnverified = "unverified"
)

// catalogOrigin is the origin of a module from a catalog entry with pin.
func catalogOrigin(pin *imagePin, noPull, ownCatalog bool) string {
	if pin == nil || noPull || ownCatalog {
		return OriginUnverified
	}
	return OriginCatalog
}

// ownCatalog reports whether the flags of install or update name another
// catalog or trust anchor than the package installs. The flags of serve
// belong to its unit and are not asked.
func ownCatalog(catalog string, s *signerFiles) bool {
	return filepath.Clean(catalog) != DefaultCatalog || filepath.Clean(s.vereinos) != DefaultSigners ||
		filepath.Clean(s.publishers) != DefaultPublisherSigners
}

// origin is the origin of the module o installs.
func (o installOptions) origin() string {
	if !o.fromCatalog {
		return OriginManual
	}
	return catalogOrigin(o.imagePin, o.noPull, o.ownCatalog)
}

// originName is the stored origin of s. One this supervisor does not know
// (written by a newer one) is no unknown origin, which the core may settle
// by the digest: it counts as unverified.
func (s *State) originName() string {
	switch s.Origin {
	case OriginUnknown, OriginCatalog, OriginManual, OriginUnverified:
		return s.Origin
	}
	return OriginUnverified
}
